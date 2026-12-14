import 'package:shared_preferences/shared_preferences.dart';

/// Servidor pareado: endereço, impressão digital pinada e credencial.
class ServerRecord {
  const ServerRecord({
    required this.host,
    required this.port,
    required this.fp,
    this.cred,
    this.name,
  });

  final String host;
  final int port;
  final String fp;
  final String? cred;
  final String? name;

  ServerRecord copyWith({String? host, int? port, String? cred, String? name}) =>
      ServerRecord(
        host: host ?? this.host,
        port: port ?? this.port,
        fp: fp,
        cred: cred ?? this.cred,
        name: name ?? this.name,
      );
}

abstract class ServerStore {
  Future<ServerRecord?> load();
  Future<void> save(ServerRecord record);

  /// Esquece o pareamento (credencial, impressão digital e endereço).
  Future<void> clear();
}

class MemoryServerStore implements ServerStore {
  ServerRecord? _record;

  @override
  Future<ServerRecord?> load() async => _record;

  @override
  Future<void> save(ServerRecord record) async => _record = record;

  @override
  Future<void> clear() async => _record = null;
}

/// Armazenamento local em SharedPreferences.
///
/// Ruling: a credencial fica aqui também (sem flutter_secure_storage). Ela só
/// vale com o certificado pinado, é revogável pela página local e o app é
/// pessoal; evita mais um plugin nativo no celular.
class PrefsServerStore implements ServerStore {
  static const _kHost = 'server.host';
  static const _kPort = 'server.port';
  static const _kFp = 'server.fp';
  static const _kCred = 'server.cred';
  static const _kName = 'server.name';

  @override
  Future<ServerRecord?> load() async {
    final p = await SharedPreferences.getInstance();
    final host = p.getString(_kHost);
    final port = p.getInt(_kPort);
    final fp = p.getString(_kFp);
    if (host == null || port == null || fp == null) return null;
    return ServerRecord(
      host: host,
      port: port,
      fp: fp,
      cred: p.getString(_kCred),
      name: p.getString(_kName),
    );
  }

  @override
  Future<void> save(ServerRecord r) async {
    final p = await SharedPreferences.getInstance();
    await p.setString(_kHost, r.host);
    await p.setInt(_kPort, r.port);
    await p.setString(_kFp, r.fp);
    await _setOrRemove(p, _kCred, r.cred);
    await _setOrRemove(p, _kName, r.name);
  }

  Future<void> _setOrRemove(SharedPreferences p, String key, String? v) async {
    if (v == null) {
      await p.remove(key);
    } else {
      await p.setString(key, v);
    }
  }

  @override
  Future<void> clear() async {
    final p = await SharedPreferences.getInstance();
    for (final k in [_kHost, _kPort, _kFp, _kCred, _kName]) {
      await p.remove(k);
    }
  }
}
