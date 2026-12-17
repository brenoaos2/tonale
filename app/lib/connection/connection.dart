import 'dart:async';
import 'dart:collection';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../protocol/codec.dart';
import '../protocol/messages.dart';
import 'backoff.dart';
import 'pairing.dart';
import 'pinned_socket.dart';
import 'server_store.dart';

enum ConnState {
  offline,
  connecting,
  online,
  reconnecting,
  versionMismatch,
  revoked,
  certChanged,
}

extension ConnStateText on ConnState {
  /// Mensagem em PT-BR; nula quando não há nada a explicar.
  String? get message => switch (this) {
        ConnState.versionMismatch =>
          'Versão incompatível: atualize o app ou o servidor.',
        ConnState.revoked =>
          'Este aparelho foi desconectado do servidor. Pareie novamente lendo o QR.',
        ConnState.certChanged =>
          'O certificado do servidor mudou. Pareie novamente lendo o QR.',
        _ => null,
      };

  /// Estados que exigem novo pareamento.
  bool get needsPairing =>
      this == ConnState.revoked || this == ConnState.certChanged;
}

class PairingFailure implements Exception {
  PairingFailure(this.message);
  final String message;
  @override
  String toString() => message;
}

/// Resposta do servidor a um `create`: a ação nova, já aprovada ou não.
class CreateReply {
  const CreateReply(this.id, {this.pending = false});
  final String id;
  final bool pending;
}

/// O servidor recusou o `create` (`err`), com o motivo que ele deu.
class CreateRejected implements Exception {
  CreateRejected(this.message);
  final String message;
  @override
  String toString() => message;
}

typedef Connector = Future<WebSocket> Function(String host, int port, String fp);

/// Conexão com o servidor: pareamento, sessão autenticada, assinaturas e
/// pedidos. Não toca em widgets; o ciclo de vida entra por [onLifecycle].
class ServerConnection {
  ServerConnection({
    required this.store,
    required this.deviceName,
    Connector? connector,
    Duration Function(int attempt)? delay,
    this.requestTimeout = const Duration(seconds: 10),
    this.heartbeat = const Duration(seconds: 10),
  })  : _connector = connector ?? connectPinned,
        _delay = delay ?? nextDelay;

  final ServerStore store;
  final String deviceName;
  final Connector _connector;
  final Duration requestTimeout;

  /// Intervalo do `ping`. Sem ele o computador derruba a conexão parada.
  final Duration heartbeat;
  Timer? _beat;
  int _silent = 0;
  final Duration Function(int) _delay;

  final _state = StreamController<ConnState>.broadcast();
  final _metrics = StreamController<MetricsMsg>.broadcast();
  final _states = StreamController<StatesMsg>.broadcast();

  ConnState _current = ConnState.offline;
  WebSocket? _ws;
  int _generation = 0;
  bool _wanted = false;
  bool _paused = false;
  Timer? _retry;
  int _attempt = 0;
  final Map<String, double?> _subs = {};
  final _catalogWaiters = Queue<Completer<CatalogMsg>>();
  final _createWaiters = Queue<Completer<CreateReply>>();
  final _pongWaiters = Queue<Completer<void>>();
  final _runWaiters = <String, Queue<Completer<RunRes>>>{};
  final _iconWaiters = <String, Completer<Uint8List?>>{};
  bool _disposed = false;
  Timer? _stable;
  StreamIterator<dynamic>? _it;

  ConnState get current => _current;
  Stream<ConnState> get state => _state.stream;
  Stream<MetricsMsg> get metrics => _metrics.stream;
  Stream<StatesMsg> get states => _states.stream;

  void _emit(ConnState s) {
    if (_current == s) return;
    _current = s;
    _state.add(s);
  }

  // ------------------------------------------------------------ sessão

  /// Conecta ao servidor pareado e mantém a conexão (com backoff).
  Future<void> start() async {
    _wanted = true;
    if (_paused) return;
    _retry?.cancel();
    final rec = await store.load();
    if (_disposed || _paused || !_wanted) return;
    if (rec?.cred == null) {
      _emit(ConnState.offline);
      return;
    }
    if (_current != ConnState.online && _current != ConnState.reconnecting) {
      _emit(ConnState.connecting);
    }
    unawaited(_open(rec!));
  }

  Future<void> _open(ServerRecord rec) async {
    final gen = ++_generation;
    try {
      final ws = await _handshake(rec, Hello(device: deviceName, cred: rec.cred));
      if (gen != _generation || _paused || _disposed) {
        await ws.it.cancel();
        await ws.socket.close();
        return;
      }
      _attach(ws.socket, ws.it, rec, gen);
    } on Object catch (e) {
      if (gen == _generation) await _onConnectError(e, rec);
    }
  }

  /// Abre o socket pinado, envia [hello] e espera o `welcome`.
  Future<({WebSocket socket, StreamIterator<dynamic> it, Welcome welcome})> _handshake(
      ServerRecord rec, Hello hello) async {
    final ws = await _connector(rec.host, rec.port, rec.fp);
    final it = StreamIterator<dynamic>(ws);
    try {
      ws.add(encode(hello));
      final first = await _next(it);
      final msg = decode(first);
      if (msg is Err) throw _ServerError(msg);
      if (msg is! Welcome) throw ProtocolException('welcome esperado');
      return (socket: ws, it: it, welcome: msg);
    } on Object {
      await it.cancel();
      await ws.close();
      rethrow;
    }
  }

  Future<String> _next(StreamIterator<dynamic> it) async {
    final ok = await it.moveNext().timeout(const Duration(seconds: 5));
    if (!ok) throw const SocketException('conexão fechada');
    return it.current as String;
  }

  void _attach(
      WebSocket ws, StreamIterator<dynamic> it, ServerRecord rec, int gen) {
    _closeSocket();
    _ws = ws;
    _it = it;
    _stable?.cancel();
    _stable = Timer(const Duration(seconds: 10), () => _attempt = 0);
    _emit(ConnState.online);
    _silent = 0;
    _beat = Timer.periodic(heartbeat, (_) => _onBeat(rec));
    unawaited(_pump(it, ws, rec, gen));
    for (final e in _subs.entries) {
      _send(Sub(topic: e.key, hz: e.value));
    }
  }

  Future<void> _pump(
      StreamIterator<dynamic> it, WebSocket ws, ServerRecord rec, int gen) async {
    try {
      while (await it.moveNext()) {
        if (gen != _generation) return;
        _silent = 0;
        _dispatch(decode(it.current as String));
      }
    } on VersionMismatchException {
      _fatal(ConnState.versionMismatch);
    } on Object {
      // Falha de leitura: cai na reconexão abaixo.
    }
    if (gen == _generation && _ws == ws) _lost(rec);
  }

  /// Três batidas sem nada do computador: a conexão morreu sem avisar.
  void _onBeat(ServerRecord rec) {
    if (++_silent > 3) {
      _lost(rec);
      return;
    }
    _send(const Ping());
  }

  void _dispatch(Object msg) {
    switch (msg) {
      case MetricsMsg m:
        _metrics.add(m);
      case StatesMsg s:
        _states.add(s);
      case CatalogMsg c:
        _complete(_catalogWaiters, c);
      case Created c:
        _complete(_createWaiters, CreateReply(c.id));
      case Pending p:
        _complete(_createWaiters, CreateReply(p.id, pending: true));
      case RunRes r:
        _completeRun(r);
      case IconMsg i:
        _completeIcon(i);
      case Pong _:
        _complete(_pongWaiters, null);
      case Err e:
        _onErr(e);
      default:
        break;
    }
  }

  /// Respostas sem pedido em espera (ex.: tardias após timeout) são descartadas.
  void _complete<T>(Queue<Completer<T>> q, T value) {
    if (q.isNotEmpty) q.removeFirst().complete(value);
  }

  void _completeIcon(IconMsg m) {
    final bytes = m.png.isEmpty ? null : base64Decode(m.png);
    _iconWaiters.remove(m.id)?.complete(bytes);
  }

  void _completeRun(RunRes r) {
    final q = _runWaiters[r.id];
    if (q == null || q.isEmpty) return;
    q.removeFirst().complete(r);
    if (q.isEmpty) _runWaiters.remove(r.id);
  }

  void _onErr(Err e) {
    switch (e.code) {
      case ErrCode.version:
        _fatal(ConnState.versionMismatch);
      case ErrCode.revoked:
      case ErrCode.auth:
        unawaited(store.clear());
        _fatal(ConnState.revoked);
      case ErrCode.denied:
      case ErrCode.pending:
        _rejectCreate(e.msg);
    }
  }

  void _rejectCreate(String msg) {
    if (_createWaiters.isEmpty) return;
    _createWaiters.removeFirst().completeError(CreateRejected(msg));
  }

  /// Erro sem recuperação automática: encerra e volta ao pareamento.
  void _fatal(ConnState s) {
    _wanted = false;
    _generation++;
    _closeSocket();
    _failWaiters(StateError(s.message ?? 'conexão encerrada'));
    _emit(s);
  }

  Future<void> _onConnectError(Object e, ServerRecord rec) async {
    switch (e) {
      case CertificateMismatch _:
        _fatal(ConnState.certChanged);
      case VersionMismatchException _:
        _fatal(ConnState.versionMismatch);
      case _ServerError s:
        _onErr(s.err);
      default:
        _lost(rec);
    }
  }

  void _lost(ServerRecord rec) {
    _closeSocket();
    _failWaiters(const SocketException('conexão perdida'));
    if (!_wanted || _paused) {
      _emit(ConnState.offline);
      return;
    }
    _emit(ConnState.reconnecting);
    final wait = _delay(_attempt++);
    _retry?.cancel();
    _retry = Timer(wait, () => unawaited(start()));
  }

  void _closeSocket() {
    _beat?.cancel();
    _retry?.cancel();
    _stable?.cancel();
    unawaited(_it?.cancel());
    _it = null;
    final ws = _ws;
    _ws = null;
    if (ws != null) unawaited(ws.close().catchError((_) {}));
  }

  void _failWaiters(Object error) {
    for (final q in [_catalogWaiters, _createWaiters, _pongWaiters]) {
      for (final c in q) {
        c.completeError(error);
      }
      q.clear();
    }
    for (final q in _runWaiters.values) {
      for (final c in q) {
        c.completeError(error);
      }
    }
    _runWaiters.clear();
    for (final c in _iconWaiters.values) {
      c.completeError(error);
    }
    _iconWaiters.clear();
  }

  void _send(Message m) => _ws?.add(encode(m));

  /// Encerra a conexão por vontade do usuário.
  Future<void> stop() async {
    _wanted = false;
    _generation++;
    _closeSocket();
    _emit(ConnState.offline);
  }

  // ---------------------------------------------------------- ciclo de vida

  /// Segundo plano: cancela `metrics` e `deck` e fecha. Ao voltar, reconecta
  /// e reassina o que estava assinado.
  void onLifecycle(AppLifecycleState s) {
    switch (s) {
      case AppLifecycleState.paused:
      case AppLifecycleState.hidden:
        pause();
      case AppLifecycleState.resumed:
        resume();
      default:
        break;
    }
  }

  void pause() {
    if (_paused) return;
    _paused = true;
    for (final topic in _subs.keys) {
      _send(Unsub(topic: topic));
    }
    _generation++;
    _closeSocket();
    _failWaiters(const SocketException('app em segundo plano'));
    if (_wanted) _emit(ConnState.offline);
  }

  void resume() {
    if (!_paused) return;
    _paused = false;
    if (_wanted) unawaited(start());
  }

  // ---------------------------------------------------------- assinaturas

  Future<void> subscribe(String topic, {double? hz}) async {
    _subs[topic] = hz;
    _send(Sub(topic: topic, hz: hz));
  }

  Future<void> unsubscribe(String topic) async {
    _subs.remove(topic);
    _send(Unsub(topic: topic));
  }

  // -------------------------------------------------------------- pedidos

  Future<T> _request<T>(Queue<Completer<T>> q, Message m) {
    if (_ws == null) return Future.error(const SocketException('offline'));
    final c = Completer<T>();
    q.add(c);
    _send(m);
    // Vencido o prazo, o pedido continua na fila: o servidor responde em
    // ordem, então a resposta atrasada é dele e não do próximo.
    return c.future.timeout(requestTimeout,
        onTimeout: () => throw TimeoutException('sem resposta'));
  }

  Future<CatalogMsg> catalog({String? q, int? offset, int? limit}) =>
      _request(_catalogWaiters, CatalogReq(q: q, offset: offset, limit: limit));

  Future<CreateReply> create(String item, [Map<String, String>? params]) =>
      _request(_createWaiters, Create(item: item, params: params));

  Future<RunRes> run(String id, {String? arg, bool force = false}) {
    if (_ws == null) return Future.error(const SocketException('offline'));
    final c = Completer<RunRes>();
    final q = _runWaiters.putIfAbsent(id, Queue.new);
    q.add(c);
    _send(Run(id: id, arg: arg, force: force));
    return c.future.timeout(requestTimeout, onTimeout: () {
      q.remove(c);
      if (q.isEmpty && identical(_runWaiters[id], q)) _runWaiters.remove(id);
      throw TimeoutException('sem resposta');
    });
  }

  /// PNG do ícone da ação [id]; nulo se o PC não tem um.
  Future<Uint8List?> icon(String id) {
    if (_ws == null) return Future.error(const SocketException('offline'));
    final waiting = _iconWaiters[id];
    if (waiting != null) return waiting.future;
    final c = _iconWaiters[id] = Completer<Uint8List?>();
    _send(IconReq(id));
    return c.future.timeout(requestTimeout, onTimeout: () {
      _iconWaiters.remove(id);
      throw TimeoutException('sem resposta');
    });
  }

  Future<void> ping() => _request(_pongWaiters, const Ping());

  // ------------------------------------------------------------ pareamento

  /// Primeiro pareamento: só por QR. Troca o token pela credencial.
  Future<ServerRecord> pairFromQr(String payload) async {
    final qr = parseQrPayload(payload);
    final rec = ServerRecord(host: qr.host, port: qr.port, fp: qr.fp);
    final welcome = await _pairHandshake(rec, Hello(device: deviceName, token: qr.token));
    final cred = welcome.cred;
    if (cred == null) throw PairingFailure('O servidor não devolveu credencial.');
    final saved = rec.copyWith(cred: cred, name: welcome.host);
    await store.save(saved);
    await start();
    return saved;
  }

  Future<Welcome> _pairHandshake(ServerRecord rec, Hello hello) async {
    try {
      final r = await _handshake(rec, hello);
      await r.it.cancel();
      await r.socket.close();
      return r.welcome;
    } on CertificateMismatch {
      throw PairingFailure('O certificado do servidor não confere com o QR.');
    } on _ServerError catch (e) {
      throw PairingFailure(_pairMessage(e.err));
    } on VersionMismatchException {
      throw PairingFailure('Versão incompatível: atualize o app ou o servidor.');
    } on Exception {
      throw PairingFailure('Não foi possível falar com o servidor.');
    }
  }

  String _pairMessage(Err e) => e.code == ErrCode.version
      ? 'Versão incompatível: atualize o app ou o servidor.'
      : 'QR recusado ou expirado. Gere outro na página do servidor.';

  /// IP manual ou endereço descoberto: só reencontra servidor JÁ pareado, com
  /// a impressão digital guardada. Nunca faz o primeiro pareamento.
  Future<bool> useAddress(String host, {int? port}) async {
    final rec = await store.load();
    if (rec == null || rec.cred == null) return false;
    final next = rec.copyWith(host: host, port: port ?? rec.port);
    if (_disposed) return false;
    try {
      final r = await _handshake(next, Hello(device: deviceName, cred: next.cred));
      await r.it.cancel();
      await r.socket.close();
    } on Object {
      return false;
    }
    if (await store.load() == null) return false; // limpo por revoked no meio
    await store.save(next);
    await stop();
    await start();
    return true;
  }

  Future<void> dispose() async {
    _disposed = true;
    await stop();
    await _state.close();
    await _metrics.close();
    await _states.close();
  }
}

class _ServerError implements Exception {
  _ServerError(this.err);
  final Err err;
}

// ------------------------------------------------------------------ Riverpod

final serverStoreProvider = Provider<ServerStore>((_) => PrefsServerStore());

final deviceNameProvider = Provider<String>((_) => 'Meu celular');

final serverConnectionProvider = Provider<ServerConnection>((ref) {
  final conn = ServerConnection(
    store: ref.watch(serverStoreProvider),
    deviceName: ref.watch(deviceNameProvider),
  );
  final observer = _LifecycleBridge(conn);
  WidgetsBinding.instance.addObserver(observer);
  ref.onDispose(() {
    WidgetsBinding.instance.removeObserver(observer);
    unawaited(conn.dispose());
  });
  return conn;
});

final connStateProvider = StreamProvider<ConnState>(
  (ref) => ref.watch(serverConnectionProvider).state,
);

class _LifecycleBridge with WidgetsBindingObserver {
  _LifecycleBridge(this.conn);
  final ServerConnection conn;

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) =>
      conn.onLifecycle(state);
}
