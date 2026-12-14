import 'dart:async';
import 'dart:typed_data';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../connection/connection.dart';
import '../../protocol/messages.dart';
import 'deck_constants.dart';
import 'deck_validation.dart';

/// Resultado de criar uma ação.
sealed class CreateResult {
  const CreateResult();
}

class CreateOk extends CreateResult {
  const CreateOk(this.id);
  final String id;
}

/// A ação existe, mas espera aprovação no PC.
class CreatePending extends CreateResult {
  const CreatePending(this.id);
  final String id;
}

class CreateFailed extends CreateResult {
  const CreateFailed(this.message);
  final String message;
}

/// Porta do deck para o servidor. Os testes a trocam por uma falsa.
abstract class DeckApi {
  Stream<StatesMsg> get states;
  Future<void> subscribe();
  Future<void> unsubscribe();
  Future<CatalogMsg> catalog({String? q, int? offset, int? limit});

  Future<CreateResult> create(String item, Map<String, String>? params);

  Future<RunRes> run(String id, {String? arg, bool force = false});

  Future<Uint8List?> icon(String id);
}

/// Implementação sobre [ServerConnection].
class ConnDeckApi implements DeckApi {
  ConnDeckApi(this._conn);
  final ServerConnection _conn;

  @override
  Stream<StatesMsg> get states => _conn.states;

  @override
  Future<void> subscribe() => _conn.subscribe(topicDeck);

  @override
  Future<void> unsubscribe() => _conn.unsubscribe(topicDeck);

  @override
  Future<CatalogMsg> catalog({String? q, int? offset, int? limit}) =>
      _conn.catalog(q: q, offset: offset, limit: limit);

  @override
  Future<RunRes> run(String id, {String? arg, bool force = false}) =>
      _conn.run(id, arg: arg, force: force);

  @override
  Future<Uint8List?> icon(String id) => _conn.icon(id);

  @override
  Future<CreateResult> create(String item, Map<String, String>? params) async {
    try {
      final r = await _conn.create(item, params);
      return r.pending ? CreatePending(r.id) : CreateOk(r.id);
    } on CreateRejected catch (e) {
      return CreateFailed(createErrorText(e.message));
    } on TimeoutException {
      return CreateFailed(createErrorText(null));
    } on Object {
      return const CreateFailed(DeckErrors.offline);
    }
  }
}

class DeckErrors {
  static const offline = 'Sem conexão com o PC.';
}

final deckApiProvider = Provider<DeckApi>(
  (ref) => ConnDeckApi(ref.watch(serverConnectionProvider)),
);

/// O comando livre só aparece se o servidor o lista (ele só o faz com
/// `execAllowed` ligado; o `welcome` não chega até o app).
final execAllowedProvider = FutureProvider.autoDispose<bool>((ref) async {
  try {
    final r = await ref
        .watch(deckApiProvider)
        .catalog(q: 'Comando livre', limit: 10);
    return r.items.any((i) => i.item == DeckKind.exec);
  } on Object {
    return false;
  }
});
