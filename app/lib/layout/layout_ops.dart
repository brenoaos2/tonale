import 'layout_model.dart';

/// Operações puras sobre a grade. Nenhuma altera a lista recebida.

bool _hits(GridItem item, Iterable<GridItem> others) =>
    others.any((o) => o.id != item.id && item.overlaps(o));

GridItem _fit(GridItem i, int cols) {
  final span = i.colSpan.clamp(1, cols);
  final rs = i.rowSpan.clamp(1, kMaxRows);
  return i.copyWith(
    colSpan: span,
    rowSpan: rs,
    col: i.col.clamp(0, cols - span),
    row: i.row.clamp(0, kMaxRows - rs),
  );
}

/// Id livre: o próprio [id] ou [id]-2, [id]-3...
String _uniqueId(String id, Set<String> taken) {
  var n = 2;
  var out = id;
  while (taken.contains(out)) {
    out = '$id-${n++}';
  }
  return out;
}

GridItem _withId(GridItem i, String id) => id == i.id
    ? i
    : GridItem(
        id: id,
        type: i.type,
        col: i.col,
        row: i.row,
        colSpan: i.colSpan,
        rowSpan: i.rowSpan,
        config: i.config,
      );

/// Primeira posição livre (varredura por linha) a partir de [fromRow].
GridItem? _place(GridItem item, List<GridItem> placed, int cols, int fromRow) {
  for (var row = fromRow; row + item.rowSpan <= kMaxRows; row++) {
    for (var col = 0; col + item.colSpan <= cols; col++) {
      final cand = item.copyWith(col: col, row: row);
      if (!_hits(cand, placed)) return cand;
    }
  }
  return null;
}

int _byPosition(GridItem a, GridItem b) =>
    a.row != b.row ? a.row.compareTo(b.row) : a.col.compareTo(b.col);

/// Reposiciona para uma grade de [cols] colunas: reduz spans ao caber, não
/// sobrepõe e não perde itens. Mantém, quando possível, a posição original.
List<GridItem> reflow(List<GridItem> items, int cols) {
  final sorted = [...items]..sort(_byPosition);
  final placed = <GridItem>[];
  final ids = <String>{};
  for (final raw in sorted) {
    final fit = _withId(_fit(raw, cols), _uniqueId(raw.id, ids));
    ids.add(fit.id);
    placed.add(
      _hits(fit, placed) ? (_place(fit, placed, cols, fit.row) ?? fit) : fit,
    );
  }
  return placed;
}

/// Move [id] para ([col],[row]). Sem [push], colisão devolve null (rejeitado).
/// Com [push], os itens atingidos descem até liberar espaço.
/// Fora dos limites da grade também devolve null.
List<GridItem>? moveItem(
  List<GridItem> items,
  String id,
  int col,
  int row, {
  required int cols,
  bool push = false,
}) {
  final cur = _find(items, id);
  if (cur == null ||
      row < 0 ||
      col < 0 ||
      col + cur.colSpan > cols ||
      row + cur.rowSpan > kMaxRows) {
    return null;
  }
  final moved = cur.copyWith(col: col, row: row);
  final others = items.where((i) => i.id != id);
  if (!push) {
    return _hits(moved, others) ? null : _replace(items, moved);
  }
  return _pushDown(moved, others.toList());
}

List<GridItem> _pushDown(GridItem fixed, List<GridItem> others) {
  final sorted = [...others]..sort(_byPosition);
  final placed = <GridItem>[fixed];
  for (final i in sorted) {
    placed.add(_settle(i, placed));
  }
  final byId = {for (final p in placed) p.id: p};
  return [
    for (final i in [fixed, ...others]) byId[i.id]!,
  ];
}

/// Desce [cand] até não bater em nenhum item já colocado.
GridItem _settle(GridItem cand, List<GridItem> placed) {
  var c = cand;
  while (_hits(c, placed)) {
    final o = placed.firstWhere(c.overlaps);
    c = c.copyWith(row: o.row + o.rowSpan);
  }
  return c;
}

/// Redimensiona [id] limitando à grade; colisão devolve null (rejeitado).
List<GridItem>? resizeItem(
  List<GridItem> items,
  String id,
  int colSpan,
  int rowSpan, {
  required int cols,
}) {
  final cur = _find(items, id);
  if (cur == null) return null;
  if (cur.col >= cols) {
    throw ArgumentError.value(cur.col, 'col', 'fora da grade');
  }
  final resized = cur.copyWith(
    colSpan: colSpan.clamp(1, cols - cur.col),
    rowSpan: rowSpan.clamp(1, kMaxRows - cur.row),
  );
  return _hits(resized, items) ? null : _replace(items, resized);
}

List<GridItem> removeItem(List<GridItem> items, String id) =>
    items.where((i) => i.id != id).toList();

/// Acrescenta [item] na primeira posição livre; ignora col/row recebidos.
/// Id já existente recebe sufixo (`id-2`). Devolve [items] sem mudança se a
/// grade estiver cheia ([kMaxItems] ou [kMaxRows]).
List<GridItem> addItem(
  List<GridItem> items,
  GridItem item, {
  required int cols,
}) {
  if (items.length >= kMaxItems) return items;
  final id = _uniqueId(item.id, {for (final i in items) i.id});
  final fit = _withId(_fit(item, cols), id);
  final placed = _place(fit, items, cols, 0);
  return placed == null ? items : [...items, placed];
}

GridItem? _find(List<GridItem> items, String id) {
  for (final i in items) {
    if (i.id == id) return i;
  }
  return null;
}

List<GridItem> _replace(List<GridItem> items, GridItem next) => [
  for (final i in items) i.id == next.id ? next : i,
];

/// Válido: ids únicos, dentro das [cols] colunas e sem sobreposição.
/// Mais de [kMaxItems] itens é inválido (evita custo quadrático).
bool isValidLayout(List<GridItem> items, int cols) {
  if (items.length > kMaxItems) return false;
  final ids = items.map((i) => i.id).toSet();
  if (ids.length != items.length) return false;
  for (var a = 0; a < items.length; a++) {
    if (items[a].col + items[a].colSpan > cols) return false;
    for (var b = a + 1; b < items.length; b++) {
      if (items[a].overlaps(items[b])) return false;
    }
  }
  return true;
}
