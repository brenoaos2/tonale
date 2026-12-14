import 'dart:io';

import 'package:crypto/crypto.dart';

/// O certificado apresentado não é o pinado (impressão digital diferente).
class CertificateMismatch implements Exception {
  @override
  String toString() => 'CertificateMismatch';
}

/// SHA-256 em hex minúsculo do DER completo do certificado.
String fingerprintOf(List<int> der) => sha256.convert(der).toString();

/// Cliente HTTP que só confia no certificado cujo SHA-256 é [fp].
HttpClient pinnedClient(String fp, {void Function()? onMismatch}) =>
    HttpClient(context: SecurityContext(withTrustedRoots: false))
      ..badCertificateCallback = (cert, h, p) {
        final ok = fingerprintOf(cert.der) == fp.toLowerCase();
        if (!ok) onMismatch?.call();
        return ok;
      };

/// Abre um WebSocket TLS que só aceita o certificado cujo SHA-256 é [fp].
///
/// O contexto não confia em nenhuma raiz do sistema, então toda cadeia cai em
/// `badCertificateCallback`, onde só a impressão digital pinada passa. A
/// validade e o nome do certificado são ignorados quando a impressão bate.
Future<WebSocket> connectPinned(
  String host,
  int port,
  String fp, {
  Duration timeout = const Duration(seconds: 5),
}) async {
  var mismatch = false;
  final client = pinnedClient(fp, onMismatch: () => mismatch = true)
    ..connectionTimeout = timeout;
  final url = Uri(scheme: 'wss', host: host, port: port);
  try {
    return await WebSocket.connect(url.toString(), customClient: client)
        .timeout(timeout);
  } on HandshakeException {
    if (mismatch) throw CertificateMismatch();
    rethrow;
  } finally {
    client.close();
  }
}
