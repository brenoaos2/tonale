/// Conteúdo do QR: `painelpc://pair?host=..&port=..&tok=..&fp=..`.
class QrPayload {
  const QrPayload({
    required this.host,
    required this.port,
    required this.token,
    required this.fp,
  });
  final String host;
  final int port;
  final String token;
  final String fp;
}

class QrFormatException implements Exception {
  QrFormatException(this.message);
  final String message;

  @override
  String toString() => 'QrFormatException: $message';
}

final _hex64 = RegExp(r'^[0-9a-fA-F]{64}$');

QrPayload parseQrPayload(String raw) {
  final Uri uri;
  try {
    uri = Uri.parse(raw.trim());
  } on FormatException {
    throw QrFormatException('QR inválido');
  }
  if (uri.scheme != 'painelpc' || uri.host != 'pair') {
    throw QrFormatException('Este QR não é do Tonale');
  }
  final q = uri.queryParameters;
  final host = (q['host'] ?? '').trim();
  final tok = q['tok'] ?? '';
  final fp = q['fp'] ?? '';
  if (host.isEmpty) throw QrFormatException('QR sem endereço do servidor');
  final port = int.tryParse(q['port'] ?? '');
  if (port == null || port < 1 || port > 65535) {
    throw QrFormatException('QR com porta inválida');
  }
  if (tok.isEmpty) throw QrFormatException('QR sem token');
  if (!_hex64.hasMatch(fp)) throw QrFormatException('QR com impressão digital inválida');
  return QrPayload(host: host, port: port, token: tok, fp: fp.toLowerCase());
}
