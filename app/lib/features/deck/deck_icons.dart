import 'dart:async';
import 'dart:typed_data';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'deck_api.dart';

/// Ícones dos apps por id de ação, guardados enquanto o app roda.
class DeckIcons extends Notifier<Map<String, Uint8List>> {
  /// Ids já pedidos (inclusive os sem ícone, para não repetir o pedido).
  final Set<String> _asked = {};

  @override
  Map<String, Uint8List> build() => const {};

  Future<void> load(String actionId) async {
    if (!_asked.add(actionId)) return;
    try {
      final png = await ref.read(deckApiProvider).icon(actionId);
      if (png != null) state = {...state, actionId: png};
    } on Object {
      _asked.remove(actionId); // falhou a rede: tenta de novo depois
    }
  }
}

final deckIconsProvider =
    NotifierProvider<DeckIcons, Map<String, Uint8List>>(DeckIcons.new);
