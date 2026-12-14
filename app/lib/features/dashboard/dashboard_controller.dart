import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../layout/layout_model.dart';
import '../../layout/layout_ops.dart';
import '../../layout/layout_store.dart';
import 'metric_widgets.dart';

final layoutStoreProvider = Provider<LayoutStore>((_) => LayoutStore());

/// Layouts do dashboard por orientação (ausente = ainda não carregado) e o
/// modo edição, que vale para qualquer orientação.
class DashboardState {
  const DashboardState({
    this.layouts = const {},
    this.editing = false,
    this.selectedId,
  });

  final Map<Orient, List<GridItem>> layouts;
  final bool editing;
  final String? selectedId;

  List<GridItem>? of(Orient o) => layouts[o];

  DashboardState withLayout(Orient o, List<GridItem> items) => DashboardState(
    layouts: {...layouts, o: items},
    editing: editing,
    selectedId: selectedId,
  );

  DashboardState withEditing({required bool editing, String? selectedId}) =>
      DashboardState(
        layouts: layouts,
        editing: editing,
        selectedId: selectedId,
      );
}

/// Estado e ações do dashboard. A lógica de grade vem das funções puras de
/// `layout/`; aqui só se carrega, aplica e persiste, sempre por orientação.
class DashboardController extends Notifier<DashboardState> {
  final Set<Orient> _loading = {};

  @override
  DashboardState build() => const DashboardState();

  LayoutStore get _store => ref.read(layoutStoreProvider);

  /// Carrega o layout da orientação [o], uma única vez.
  Future<void> ensureLoaded(Orient o) async {
    if (state.of(o) != null || !_loading.add(o)) return;
    try {
      final items = await _store.load(o, screenDashboard);
      if (state.of(o) == null) state = state.withLayout(o, items);
    } finally {
      _loading.remove(o);
    }
  }

  // ------------------------------------------------------------- edição

  void startEditing({String? select}) =>
      state = state.withEditing(editing: true, selectedId: select);

  void finishEditing() => state = state.withEditing(editing: false);

  void select(String? id) =>
      state = state.withEditing(editing: state.editing, selectedId: id);

  /// Move [id] para a célula ([col],[row]) da orientação [o], empurrando
  /// quem estiver no caminho. Fora da grade, a posição é limitada às bordas.
  Future<void> move(Orient o, String id, int col, int row) {
    final item = _find(o, id);
    if (item == null) return Future.value();
    final maxCol = colsFor(o) - item.colSpan;
    final next = moveItem(
      state.of(o)!,
      id,
      col.clamp(0, maxCol),
      row < 0 ? 0 : row,
      cols: colsFor(o),
      push: true,
    );
    return _commit(o, next);
  }

  /// Soma [dCols]/[dRows] ao tamanho de [id]; colisão ou limite = ignora.
  Future<void> resizeBy(Orient o, String id, {int dCols = 0, int dRows = 0}) {
    final item = _find(o, id);
    if (item == null) return Future.value();
    final next = resizeItem(
      state.of(o)!,
      id,
      item.colSpan + dCols,
      item.rowSpan + dRows,
      cols: colsFor(o),
    );
    return _commit(o, next);
  }

  Future<void> remove(Orient o, String id) async {
    final items = state.of(o);
    if (items == null) return;
    await _commit(o, removeItem(items, id));
    select(null);
  }

  /// Troca o tipo de [id], mantendo posição e tamanho.
  Future<void> changeType(Orient o, String id, String type) {
    final item = _find(o, id);
    if (item == null) return Future.value();
    final swapped = GridItem(
      id: id,
      type: type,
      col: item.col,
      row: item.row,
      colSpan: item.colSpan,
      rowSpan: item.rowSpan,
    );
    return _commit(o, [for (final i in state.of(o)!) i.id == id ? swapped : i]);
  }

  /// Acrescenta um widget do [type] na primeira posição livre.
  Future<void> add(Orient o, String type) async {
    final items = state.of(o);
    final kind = kindOf(type);
    if (items == null || kind == null) return;
    final id = _newId(type, items);
    final item = GridItem(
      id: id,
      type: type,
      col: 0,
      row: 0,
      colSpan: kind.colSpan,
      rowSpan: kind.rowSpan,
    );
    await _commit(o, addItem(items, item, cols: colsFor(o)));
    select(id);
  }

  GridItem? _find(Orient o, String id) {
    for (final i in state.of(o) ?? const <GridItem>[]) {
      if (i.id == id) return i;
    }
    return null;
  }

  /// Aplica e persiste só a orientação [o]; [next] nulo = rejeitado.
  Future<void> _commit(Orient o, List<GridItem>? next) async {
    if (next == null) return;
    state = state.withLayout(o, next);
    await _store.save(o, screenDashboard, next);
  }
}

String _newId(String type, List<GridItem> items) {
  final ids = items.map((i) => i.id).toSet();
  for (var n = 1; ; n++) {
    final id = '$type-$n';
    if (!ids.contains(id)) return id;
  }
}

final dashboardControllerProvider =
    NotifierProvider<DashboardController, DashboardState>(
      DashboardController.new,
    );
