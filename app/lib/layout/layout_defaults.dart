import 'layout_model.dart';
import 'layout_ops.dart';

/// Layouts de fábrica, desenhados para a grade horizontal (12 colunas); a
/// vertical vem de [reflow].
const List<GridItem> _dashboardLandscape = [
  GridItem(
    id: 'cpu',
    type: typeGaugeCpu,
    col: 0,
    row: 0,
    colSpan: 3,
    rowSpan: 2,
  ),
  GridItem(
    id: 'gpu',
    type: typeGaugeGpu,
    col: 3,
    row: 0,
    colSpan: 3,
    rowSpan: 2,
  ),
  GridItem(id: 'ram', type: typeRam, col: 6, row: 0, colSpan: 3, rowSpan: 2),
  GridItem(id: 'disk', type: typeDisk, col: 9, row: 0, colSpan: 3, rowSpan: 2),
  GridItem(
    id: 'cpu-chart',
    type: typeChartCpu,
    col: 0,
    row: 2,
    colSpan: 6,
    rowSpan: 2,
  ),
  GridItem(id: 'net', type: typeNet, col: 6, row: 2, colSpan: 6, rowSpan: 2),
  GridItem(
    id: 'cores',
    type: typeCores,
    col: 0,
    row: 4,
    colSpan: 12,
    rowSpan: 2,
  ),
  GridItem(id: 'top', type: typeTop, col: 0, row: 6, colSpan: 6, rowSpan: 3),
  GridItem(id: 'wsl', type: typeWsl, col: 6, row: 6, colSpan: 6, rowSpan: 3),
  GridItem(id: 'power', type: typePower, col: 0, row: 9, colSpan: 3, rowSpan: 2),
  GridItem(id: 'temp', type: typeTemp, col: 3, row: 9, colSpan: 3, rowSpan: 2),
];

const List<GridItem> _deckLandscape = [
  GridItem(id: 'mute', type: typeMute, col: 0, row: 0, colSpan: 2, rowSpan: 2),
  GridItem(
    id: 'vol-down',
    type: typeVolDown,
    col: 2,
    row: 0,
    colSpan: 2,
    rowSpan: 2,
  ),
  GridItem(
    id: 'vol-up',
    type: typeVolUp,
    col: 4,
    row: 0,
    colSpan: 2,
    rowSpan: 2,
  ),
  GridItem(
    id: 'play',
    type: typePlayPause,
    col: 6,
    row: 0,
    colSpan: 2,
    rowSpan: 2,
  ),
  GridItem(id: 'next', type: typeNext, col: 8, row: 0, colSpan: 2, rowSpan: 2),
];

List<GridItem> defaultLayout(Orient o, String screen) {
  // Página nova do deck começa vazia.
  if (screen != screenDeck && isDeckScreen(screen)) return [];
  final base = screen == screenDeck ? _deckLandscape : _dashboardLandscape;
  return o == Orient.landscape ? List.of(base) : reflow(base, colsFor(o));
}
