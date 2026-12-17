import 'dart:io';

import 'pinned_socket.dart';
import 'server_store.dart';

const Duration _timeout = Duration(seconds: 15);

/// Pedido HTTPS ao computador pareado, com certificado fixado. [wait] é o
/// prazo da resposta; status fora de 200 e 204 vira [HttpException].
Future<T> serverRequest<T>(
  ServerStore store,
  String method,
  String path,
  Future<T> Function(HttpClientResponse r) read, {
  Duration wait = _timeout,
}) async {
  final rec = await store.load();
  final cred = rec?.cred;
  if (rec == null || cred == null) throw const SocketException('sem par');
  final client = pinnedClient(rec.fp)..connectionTimeout = _timeout;
  try {
    final url = Uri(
      scheme: 'https',
      host: rec.host,
      port: rec.port,
      path: path,
    );
    final req = await client.openUrl(method, url).timeout(_timeout);
    req.headers.set(HttpHeaders.authorizationHeader, 'Bearer $cred');
    final res = await req.close().timeout(wait);
    if (res.statusCode != 200 && res.statusCode != 204) {
      throw HttpException('HTTP ${res.statusCode}');
    }
    return await read(res);
  } finally {
    client.close(force: true);
  }
}
