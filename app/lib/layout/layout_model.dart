/// Orientação da tela; cada uma tem seu próprio layout.
enum Orient { portrait, landscape }

/// Telas com layout editável.
const String screenDashboard = 'dashboard';
const String screenDeck = 'deck';

final RegExp _extraDeck = RegExp(r'^deck\.p[0-9]{1,3}$');

/// O deck tem várias páginas: `deck` (a primeira) e `deck.pN`.
bool isDeckScreen(String screen) =>
    screen == screenDeck || _extraDeck.hasMatch(screen);

/// Colunas da grade por orientação. As linhas não têm limite (rolagem).
const int landscapeCols = 12;
const int portraitCols = 6;

int colsFor(Orient o) => o == Orient.landscape ? landscapeCols : portraitCols;

Orient otherOrient(Orient o) =>
    o == Orient.landscape ? Orient.portrait : Orient.landscape;

/// Limites únicos, usados pelas operações e pelo decoder.
const int kMaxRows = 10000;
const int kMaxItems = 200;
const int kMaxLayoutJsonChars = 64 * 1024;

/// Tipos de item do dashboard (usados pela Tarefa 18).
const String typeGaugeCpu = 'gauge.cpu';
const String typeGaugeGpu = 'gauge.gpu';
const String typeRam = 'ram';
const String typeChartCpu = 'chart.cpu';
const String typeDisk = 'disk';
const String typeNet = 'net';
const String typeCores = 'cores';
const String typeTop = 'top';
const String typeWsl = 'wsl';
const String typePower = 'power';
const String typeTemp = 'temp';
const String typeSpeed = 'speed';

/// Tipos de botão do deck (usados pela Tarefa 19).
const String typeMute = 'deck.mute';
const String typeVolDown = 'deck.vol_down';
const String typeVolUp = 'deck.vol_up';
const String typePlayPause = 'deck.play_pause';
const String typeNext = 'deck.next';

/// Item posicionado na grade (célula de origem e extensão em células).
class GridItem {
  const GridItem({
    required this.id,
    required this.type,
    required this.col,
    required this.row,
    this.colSpan = 1,
    this.rowSpan = 1,
    this.config = const {},
  });

  final String id;
  final String type;
  final int col;
  final int row;
  final int colSpan;
  final int rowSpan;
  final Map<String, dynamic> config;

  GridItem copyWith({int? col, int? row, int? colSpan, int? rowSpan}) =>
      GridItem(
        id: id,
        type: type,
        col: col ?? this.col,
        row: row ?? this.row,
        colSpan: colSpan ?? this.colSpan,
        rowSpan: rowSpan ?? this.rowSpan,
        config: config,
      );

  bool overlaps(GridItem o) =>
      col < o.col + o.colSpan &&
      o.col < col + colSpan &&
      row < o.row + o.rowSpan &&
      o.row < row + rowSpan;

  Map<String, dynamic> toJson() => {
    'id': id,
    'type': type,
    'col': col,
    'row': row,
    'colSpan': colSpan,
    'rowSpan': rowSpan,
    'config': config,
  };

  /// Lança [FormatException] se o JSON não descrever um item válido.
  factory GridItem.fromJson(Object? j) {
    if (j is! Map<String, dynamic>) throw const FormatException('item');
    final config = j['config'] ?? const <String, dynamic>{};
    if (config is! Map<String, dynamic>) throw const FormatException('config');
    final item = GridItem(
      id: _str(j['id']),
      type: _str(j['type']),
      col: _int(j['col'], min: 0),
      row: _int(j['row'], min: 0),
      colSpan: _int(j['colSpan'], min: 1),
      rowSpan: _int(j['rowSpan'], min: 1),
      config: Map.unmodifiable(config),
    );
    if (item.row + item.rowSpan > kMaxRows) throw const FormatException('row');
    return item;
  }

  @override
  bool operator ==(Object other) =>
      other is GridItem &&
      other.id == id &&
      other.type == type &&
      other.col == col &&
      other.row == row &&
      other.colSpan == colSpan &&
      other.rowSpan == rowSpan &&
      _sameJson(other.config, config);

  @override
  int get hashCode => Object.hash(id, type, col, row, colSpan, rowSpan);

  @override
  String toString() => 'GridItem($id $type @$col,$row ${colSpan}x$rowSpan)';
}

String _str(Object? v) {
  if (v is! String || v.isEmpty) throw const FormatException('string');
  return v;
}

int _int(Object? v, {required int min}) {
  if (v is! int || v < min || v > kMaxRows) throw const FormatException('int');
  return v;
}

bool _sameJson(Object? a, Object? b) {
  if (a is Map && b is Map) {
    return a.length == b.length &&
        a.keys.every((k) => b.containsKey(k) && _sameJson(a[k], b[k]));
  }
  if (a is List && b is List) {
    return a.length == b.length &&
        List.generate(a.length, (i) => _sameJson(a[i], b[i])).every((x) => x);
  }
  return a == b;
}
