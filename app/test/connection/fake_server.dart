import 'dart:async';
import 'dart:convert';
import 'dart:io';

/// Servidor WebSocket TLS local para testes (certificado de test/fixtures).
class FakeServer {
  FakeServer._(this._http);

  final HttpServer _http;
  final received = <Map<String, dynamic>>[];
  final sockets = <WebSocket>[];
  final _msgs = StreamController<Map<String, dynamic>>.broadcast();

  /// Resposta ao `hello` (JSON); `null` usa um welcome padrão com cred.
  Map<String, dynamic>? helloReply;
  int connections = 0;

  /// Falso simula um computador que parou de responder.
  bool answerPing = true;

  int get port => _http.port;
  Stream<Map<String, dynamic>> get messages => _msgs.stream;

  static Future<FakeServer> start({String cert = 'server'}) async {
    final ctx = SecurityContext()
      ..useCertificateChain('test/fixtures/$cert.pem')
      ..usePrivateKey('test/fixtures/$cert.key');
    final http = await HttpServer.bindSecure('127.0.0.1', 0, ctx);
    final s = FakeServer._(http);
    http.listen(s._onRequest);
    return s;
  }

  Future<void> _onRequest(HttpRequest req) async {
    final ws = await WebSocketTransformer.upgrade(req);
    connections++;
    sockets.add(ws);
    ws.listen((raw) {
      final m = jsonDecode(raw as String) as Map<String, dynamic>;
      received.add(m);
      if (!_msgs.isClosed) _msgs.add(m);
      if (m['t'] == 'ping' && answerPing) {
        ws.add(jsonEncode({'t': 'pong'}));
      }
      if (m['t'] == 'hello') {
        ws.add(jsonEncode(helloReply ??
            {'t': 'welcome', 'v': 3, 'host': 'PC-TESTE', 'cred': 'cred-1', 'execAllowed': false}));
      }
    });
  }

  void sendAll(Map<String, dynamic> m) {
    for (final ws in sockets) {
      ws.add(jsonEncode(m));
    }
  }

  List<Map<String, dynamic>> ofType(String t) =>
      received.where((m) => m['t'] == t).toList();

  Future<void> close() async {
    await _http.close(force: true);
    await _msgs.close();
  }
}

/// Espera até [cond] ser verdadeira.
Future<void> until(bool Function() cond,
    {Duration timeout = const Duration(seconds: 5)}) async {
  final end = DateTime.now().add(timeout);
  while (!cond()) {
    if (DateTime.now().isAfter(end)) throw TimeoutException('condição não atendida');
    await Future<void>.delayed(const Duration(milliseconds: 10));
  }
}
