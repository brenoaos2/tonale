/// (De)serialização do protocolo v1.
library;

import 'dart:convert';

import 'json_util.dart';
import 'messages.dart';

export 'json_util.dart' show ProtocolException, VersionMismatchException;

typedef _Parser = Message Function(Json);

class _Spec {
  const _Spec(this.keys, this.parse, {this.versioned = false});
  final Set<String> keys;
  final _Parser parse;
  final bool versioned;
}

final Map<String, _Spec> _specs = {
  'hello': _Spec(Hello.keys, Hello.fromJson, versioned: true),
  'sub': _Spec(Sub.keys, Sub.fromJson, versioned: true),
  'unsub': _Spec(Unsub.keys, Unsub.fromJson, versioned: true),
  'create': _Spec(Create.keys, Create.fromJson, versioned: true),
  'run': _Spec(Run.keys, Run.fromJson, versioned: true),
  'ping': _Spec(Ping.keys, (_) => const Ping(), versioned: true),
  'welcome': _Spec(Welcome.keys, Welcome.fromJson, versioned: true),
  'err': _Spec(Err.keys, Err.fromJson),
  'metrics': _Spec(MetricsMsg.keys, MetricsMsg.fromJson),
  'created': _Spec(IdMsg.keys, (j) => Created(req<String>(j, 'id'))),
  'pending': _Spec(IdMsg.keys, (j) => Pending(req<String>(j, 'id'))),
  'approved': _Spec(IdMsg.keys, (j) => Approved(req<String>(j, 'id'))),
  'rejected': _Spec(IdMsg.keys, (j) => Rejected(req<String>(j, 'id'))),
  'states': _Spec(StatesMsg.keys, StatesMsg.fromJson),
  'runres': _Spec(RunRes.keys, RunRes.fromJson),
  'pong': _Spec(Pong.keys, (_) => const Pong()),
};

// `catalog` existe nos dois sentidos; só o pedido do cliente leva `v`.
final _catalogReq = _Spec(CatalogReq.keys, CatalogReq.fromJson, versioned: true);
final _catalogMsg = _Spec(CatalogMsg.keys, CatalogMsg.fromJson);

// `icon` também: o pedido leva `v`, a resposta não.
final _iconReq = _Spec(IconReq.keys, IconReq.fromJson, versioned: true);
final _iconMsg = _Spec(IconMsg.keys, IconMsg.fromJson);

_Spec _specFor(String type, Json raw) {
  if (type == 'icon') return raw.containsKey('v') ? _iconReq : _iconMsg;
  if (type == 'catalog') {
    return raw.containsKey('v') ? _catalogReq : _catalogMsg;
  }
  final spec = _specs[type];
  if (spec == null) throw ProtocolException('tipo desconhecido: "$type"');
  return spec;
}

/// Lê uma mensagem (de qualquer sentido). Lança [ProtocolException] para JSON
/// inválido, tipo desconhecido ou campo inesperado, e
/// [VersionMismatchException] quando `v` difere da versão suportada.
Object decode(String json) {
  final Object? raw;
  try {
    raw = jsonDecode(json);
  } on FormatException catch (e) {
    throw ProtocolException('JSON inválido: ${e.message}');
  }
  if (raw is! Map) throw ProtocolException('objeto JSON esperado');
  final obj = Map<String, dynamic>.from(raw);
  final type = obj['t'];
  if (type is! String || type.isEmpty) {
    throw ProtocolException('tipo ausente');
  }
  final spec = _specFor(type, obj);
  if (spec.versioned) checkVersion(obj);
  return spec.parse(strictObject(obj, spec.keys, type));
}

/// Serializa uma mensagem, fixando `t`.
String encode(Object msg) {
  if (msg is! Message) {
    throw ProtocolException('tipo não codificável: ${msg.runtimeType}');
  }
  return jsonEncode(msg.toJson());
}
