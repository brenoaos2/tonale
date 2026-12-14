/// Erros e utilitários de leitura estrita de JSON do protocolo.
library;

/// Mensagem malformada, tipo desconhecido ou campo inesperado.
class ProtocolException implements Exception {
  ProtocolException(this.message);
  final String message;

  @override
  String toString() => 'ProtocolException: $message';
}

/// `v` ausente ou diferente da versão suportada.
class VersionMismatchException extends ProtocolException {
  VersionMismatchException(Object? got)
      : super('versão incompatível: $got (suportada: $protocolVersion)');
}

const int protocolVersion = 3;

typedef Json = Map<String, dynamic>;

/// Rejeita campos fora de [allowed] (equivale a DisallowUnknownFields).
Json strictObject(Object? raw, Set<String> allowed, String what) {
  if (raw is! Map) throw ProtocolException('$what: objeto esperado');
  final json = Map<String, dynamic>.from(raw);
  for (final key in json.keys) {
    if (!allowed.contains(key)) {
      throw ProtocolException('$what: campo desconhecido "$key"');
    }
  }
  return json;
}

T req<T>(Json j, String key) {
  final v = j[key];
  if (v is T) return v;
  throw ProtocolException('campo "$key" ausente ou com tipo inválido');
}

T? opt<T>(Json j, String key) {
  final v = j[key];
  if (v == null) return null;
  if (v is T) return v;
  throw ProtocolException('campo "$key" com tipo inválido');
}

double reqNum(Json j, String key) => req<num>(j, key).toDouble();

double? optNum(Json j, String key) => opt<num>(j, key)?.toDouble();

int reqInt(Json j, String key) => req<num>(j, key).toInt();

List<double> reqNumList(Json j, String key) =>
    req<List<dynamic>>(j, key).map((e) {
      if (e is num) return e.toDouble();
      throw ProtocolException('campo "$key": número esperado');
    }).toList();

/// Verifica `v` do objeto bruto, antes da leitura estrita.
void checkVersion(Json raw) {
  final v = raw['v'];
  if (v != protocolVersion) throw VersionMismatchException(v);
}
