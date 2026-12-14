import 'dart:typed_data';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../layout/layout_model.dart';
import 'deck_button.dart';
import 'deck_constants.dart';
import 'deck_icons.dart';
import 'deck_model.dart';
import 'deck_state.dart';

/// Geometria da grade: células de largura igual; altura pela orientação.
class DeckGeometry {
  DeckGeometry({required this.width, required this.cols, required this.cellH});

  final double width;
  final int cols;
  final double cellH;

  double get cellW => (width - kDeckGap * (cols - 1)) / cols;
  double get strideX => cellW + kDeckGap;
  double get strideY => cellH + kDeckGap;

  Rect rectOf(GridItem i) =>
      Rect.fromLTWH(i.col * strideX, i.row * strideY, cellW, cellH);
}

int totalRows(List<GridItem> items) =>
    items.fold(0, (m, i) => i.row + 1 > m ? i.row + 1 : m);

/// Altura da célula: na horizontal, 3 linhas preenchem a área (nunca menos
/// de 72 dp); na vertical, valor fixo do mockup.
double cellHeightFor(Orient o, double availableH) {
  if (o == Orient.portrait) return kDeckPortraitCellH;
  final fit =
      (availableH - kDeckGap * (kDeckLandscapeRows - 1)) / kDeckLandscapeRows;
  return fit < kDeckMinButtonLandscape ? kDeckMinButtonLandscape : fit;
}

typedef DropCallback = void Function(String id, int col, int row);

class DeckGrid extends ConsumerWidget {
  const DeckGrid({
    super.key,
    required this.orient,
    required this.items,
    required this.editing,
    required this.onTap,
    required this.onRemove,
    required this.onHold,
    required this.onDrop,
  });

  final Orient orient;
  final List<GridItem> items;
  final bool editing;
  final void Function(GridItem) onTap;
  final void Function(GridItem) onRemove;
  /// Segurar fora do modo edição.
  final void Function(GridItem) onHold;
  final DropCallback onDrop;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final view = ref.watch(deckFeedProvider);
    final icons = ref.watch(deckIconsProvider);
    return LayoutBuilder(
      builder: (context, box) {
        final geo = DeckGeometry(
          width: box.maxWidth - 2 * kDeckGap,
          cols: deckCols(orient),
          cellH: cellHeightFor(orient, box.maxHeight - 2 * kDeckGap),
        );
        final rows = totalRows(items);
        return SingleChildScrollView(
          padding: const EdgeInsets.all(kDeckGap),
          child: SizedBox(
            width: geo.width,
            height: rows < 1 ? 0 : rows * geo.strideY - kDeckGap,
            child: Stack(
              children: [
                for (final i in items) _tile(geo, view, icons[DeckButton.of(i).actionId], i),
              ],
            ),
          ),
        );
      },
    );
  }

  Widget _tile(
    DeckGeometry geo,
    DeckView view,
    Uint8List? icon,
    GridItem i,
  ) {
    final b = DeckButton.of(i);
    return Positioned.fromRect(
      key: ValueKey(i.id),
      rect: geo.rectOf(i),
      child: _DragTile(
        editing: editing,
        onHold: () => onHold(i),
        onDrop: (d) => onDrop(
          i.id,
          i.col + (d.dx / geo.strideX).round(),
          i.row + (d.dy / geo.strideY).round(),
        ),
        child: DeckButtonView(
          button: b,
          appIcon: icon,
          status: view.statusOf(b.actionId),
          notice: view.notices[b.id],
          busy: view.busy.contains(b.id),
          background: _inBackground(view, b),
          flashing: view.flashing.contains(b.id),
          editing: editing,
          onTap: () => onTap(i),
          onRemove: () => onRemove(i),
        ),
      ),
    );
  }
}

bool _inBackground(DeckView view, DeckButton b) {
  final id = b.actionId;
  if (id == null || b.kind != DeckKind.app) return false;
  final s = view.stateOf(id);
  return s != null && s.active && !s.front;
}

/// Fora da edição, segurar avisa o dono; em edição, segurar e arrastar move.
class _DragTile extends StatefulWidget {
  const _DragTile({
    required this.editing,
    required this.onHold,
    required this.onDrop,
    required this.child,
  });

  final bool editing;
  final VoidCallback onHold;
  final ValueChanged<Offset> onDrop;
  final Widget child;

  @override
  State<_DragTile> createState() => _DragTileState();
}

class _DragTileState extends State<_DragTile> {
  Offset _delta = Offset.zero;
  bool _dragging = false;

  void _start() {
    if (!widget.editing) return widget.onHold();
    setState(() => _dragging = true);
  }

  void _end() {
    final d = _delta;
    final was = _dragging;
    setState(() {
      _delta = Offset.zero;
      _dragging = false;
    });
    if (was) widget.onDrop(d);
  }

  @override
  Widget build(BuildContext context) => GestureDetector(
        behavior: HitTestBehavior.translucent,
        onLongPressStart: (_) => _start(),
        onLongPressMoveUpdate: (d) {
          if (_dragging) setState(() => _delta = d.offsetFromOrigin);
        },
        onLongPressEnd: (_) => _end(),
        child: Transform.translate(offset: _delta, child: widget.child),
      );
}
