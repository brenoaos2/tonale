import 'package:flutter/foundation.dart';

import '../../protocol/messages.dart';
import 'deck_api.dart';

/// Lista paginada do catálogo do servidor. A busca é feita no servidor (sem
/// acento, sem caixa); o filtro por tipo é local, e páginas sem itens do tipo
/// pedido avançam sozinhas. Respostas de buscas antigas são descartadas.
class CatalogPager extends ChangeNotifier {
  CatalogPager(
    this._api, {
    required this.kinds,
    this.prefix = '',
    this.pageSize = 50,
  });

  final DeckApi _api;
  final Set<String> kinds;

  /// Começo exigido do ID do item (vazio = qualquer um).
  final String prefix;
  final int pageSize;

  final List<CatalogItem> items = [];
  int _total = 0;
  int _offset = 0;
  int _gen = 0;
  bool _started = false;
  bool loading = false;
  String? error;

  bool get hasMore => !_started || _offset < _total;

  /// Nova busca (texto vazio = tudo).
  Future<void> search(String q) {
    _gen++;
    items.clear();
    _total = 0;
    _offset = 0;
    _started = false;
    loading = false;
    error = null;
    _query = q.trim();
    return loadMore();
  }

  String _query = '';
  String get query => _query;

  Future<void> loadMore() async {
    if (loading || !hasMore) return;
    final gen = _gen;
    loading = true;
    notifyListeners();
    try {
      await _fillPage(gen);
    } on Object {
      if (gen == _gen) error = 'Não foi possível carregar a lista do PC.';
    } finally {
      if (gen == _gen) {
        loading = false;
        notifyListeners();
      }
    }
  }

  /// Busca páginas até achar algo visível ou acabar o catálogo.
  Future<void> _fillPage(int gen) async {
    var gained = 0;
    while (gained == 0 && hasMore) {
      final r = await _api.catalog(
        q: _query.isEmpty ? null : _query,
        offset: _offset,
        limit: pageSize,
      );
      if (gen != _gen) return;
      gained = _absorb(r);
    }
  }

  int _absorb(CatalogMsg r) {
    _started = true;
    _total = r.total;
    // Página vazia com total maior: encerra para não repetir o pedido.
    _offset = r.items.isEmpty ? _total : r.offset + r.items.length;
    final visible = r.items
        .where((i) => kinds.contains(i.kind) && i.item.startsWith(prefix))
        .toList();
    items.addAll(visible);
    return visible.length;
  }
}
