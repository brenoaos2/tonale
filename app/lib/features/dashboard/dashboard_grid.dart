import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../app_shell.dart';
import '../../connection/connection.dart';
import '../../layout/layout_model.dart';
import 'dashboard_controller.dart';
import 'metric_widgets.dart';
import 'metrics_feed.dart';

const double kGridGap = 8;
const double kMinRowHeight = 56;

/// Geometria da grade: tamanho da célula e posição de cada item.
class GridGeometry {
  GridGeometry({required this.width, required this.cols, required this.rowH});

  final double width;
  final int cols;
  final double rowH;

  double get cellW => (width - kGridGap * (cols - 1)) / cols;
  double get strideX => cellW + kGridGap;
  double get strideY => rowH + kGridGap;

  Rect rectOf(GridItem i) => Rect.fromLTWH(
    i.col * strideX,
    i.row * strideY,
    i.colSpan * cellW + (i.colSpan - 1) * kGridGap,
    i.rowSpan * rowH + (i.rowSpan - 1) * kGridGap,
  );
}

int totalRows(List<GridItem> items) =>
    items.fold(0, (m, i) => i.row + i.rowSpan > m ? i.row + i.rowSpan : m);

/// Linha cujo conteúdo cabe na altura disponível, sem passar de um mínimo.
double rowHeightFor(double availableH, int rows) {
  final fit = (availableH - kGridGap * (rows - 1)) / (rows < 1 ? 1 : rows);
  return fit < kMinRowHeight ? kMinRowHeight : fit;
}

class DashboardGrid extends ConsumerWidget {
  const DashboardGrid({
    super.key,
    required this.orient,
    required this.items,
    this.editing = false,
    this.selectedId,
  });

  final Orient orient;
  final List<GridItem> items;
  final bool editing;
  final String? selectedId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final online = ref.watch(shownConnStatusProvider) == ConnState.online;
    // Fora de linha não se mostram números velhos: tudo vira "indisponível".
    final view = online ? ref.watch(metricsFeedProvider) : const MetricsView();
    return LayoutBuilder(
      builder: (context, box) {
        final geo = GridGeometry(
          width: box.maxWidth - 2 * kGridGap,
          cols: colsFor(orient),
          rowH: rowHeightFor(box.maxHeight - 2 * kGridGap, totalRows(items)),
        );
        final rows = totalRows(items);
        return SingleChildScrollView(
          padding: const EdgeInsets.all(kGridGap),
          child: SizedBox(
            width: geo.width,
            height: rows * geo.strideY,
            child: Stack(
              children: [
                for (final i in items)
                  Positioned.fromRect(
                    key: ValueKey(i.id),
                    rect: geo.rectOf(i),
                    child: _Tile(
                      editing: editing,
                      selected: i.id == selectedId,
                      onEnterEdit: () =>
                          _controller(ref).startEditing(select: i.id),
                      onTap: () => _controller(ref).select(i.id),
                      onDrop: (d) => _drop(ref, geo, i, d),
                      child: buildMetricWidget(i.type, view),
                    ),
                  ),
              ],
            ),
          ),
        );
      },
    );
  }

  DashboardController _controller(WidgetRef ref) =>
      ref.read(dashboardControllerProvider.notifier);

  void _drop(WidgetRef ref, GridGeometry geo, GridItem i, Offset delta) {
    final col = i.col + (delta.dx / geo.strideX).round();
    final row = i.row + (delta.dy / geo.strideY).round();
    _controller(ref).move(orient, i.id, col, row);
  }
}

/// Moldura de um widget: segurar entra no modo edição; já em edição, segurar
/// e arrastar move, e tocar seleciona.
class _Tile extends StatefulWidget {
  const _Tile({
    required this.editing,
    required this.selected,
    required this.onEnterEdit,
    required this.onTap,
    required this.onDrop,
    required this.child,
  });

  final bool editing;
  final bool selected;
  final VoidCallback onEnterEdit;
  final VoidCallback onTap;
  final ValueChanged<Offset> onDrop;
  final Widget child;

  @override
  State<_Tile> createState() => _TileState();
}

class _TileState extends State<_Tile> {
  Offset _delta = Offset.zero;
  bool _dragging = false;

  void _start() {
    if (!widget.editing) return widget.onEnterEdit();
    setState(() => _dragging = true);
  }

  void _end() {
    final wasDragging = _dragging;
    final d = _delta;
    setState(() {
      _delta = Offset.zero;
      _dragging = false;
    });
    if (wasDragging) widget.onDrop(d);
  }

  @override
  Widget build(BuildContext context) {
    final border = widget.selected
        ? Border.all(color: Theme.of(context).colorScheme.primary, width: 3)
        : null;
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: widget.editing ? widget.onTap : null,
      onLongPressStart: (_) => _start(),
      onLongPressMoveUpdate: (d) {
        if (_dragging) setState(() => _delta = d.offsetFromOrigin);
      },
      onLongPressEnd: (_) => _end(),
      child: Transform.translate(
        offset: _delta,
        child: DecoratedBox(
          position: DecorationPosition.foreground,
          decoration: BoxDecoration(
            border: border,
            borderRadius: BorderRadius.circular(12),
          ),
          // Em edição, o toque é da moldura; fora dela, o widget pode usá-lo.
          child: IgnorePointer(ignoring: widget.editing, child: widget.child),
        ),
      ),
    );
  }
}
