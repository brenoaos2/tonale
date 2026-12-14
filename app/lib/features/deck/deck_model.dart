import '../../layout/layout_model.dart';
import '../../layout/layout_ops.dart';
import '../../protocol/messages.dart';
import 'deck_constants.dart';

/// Metadados dos botões de fábrica (sem `actionId` até o primeiro toque).
class _Preset {
  const _Preset(this.item, this.kind, this.label, this.icon, [this.step]);
  final String item;
  final String kind;
  final String label;
  final String icon;
  final int? step;
}

const Map<String, _Preset> _presets = {
  typeMute: _Preset('audio:mute', DeckKind.mute, 'Mudo', 'volume_off'),
  typeVolDown: _Preset(
      'audio:volume', DeckKind.volume, 'Volume −', 'volume_down', -kVolumeStep),
  typeVolUp: _Preset(
      'audio:volume', DeckKind.volume, 'Volume +', 'volume_up', kVolumeStep),
  typePlayPause:
      _Preset('media:playpause', DeckKind.media, 'Play/Pausa', 'play_pause'),
  typeNext: _Preset('media:next', DeckKind.media, 'Próxima', 'skip_next'),
};

/// Leitura tipada de um [GridItem] do deck.
class DeckButton {
  DeckButton._({
    required this.id,
    required this.actionId,
    required this.item,
    required this.kind,
    required this.label,
    required this.icon,
    required this.step,
  });

  final String id;
  final String? actionId;

  /// Item do catálogo usado para criar a ação (botões de fábrica).
  final String? item;
  final String kind;
  final String label;
  final String icon;

  /// Passo de volume (+/-) ou nulo.
  final int? step;

  factory DeckButton.of(GridItem g) {
    final p = _presets[g.type];
    final c = g.config;
    return DeckButton._(
      id: g.id,
      actionId: _s(c[cfgActionId]),
      item: _s(c[cfgItem]) ?? p?.item,
      kind: _s(c[cfgKind]) ?? p?.kind ?? DeckKind.app,
      label: _s(c[cfgLabel]) ?? p?.label ?? g.id,
      icon: _s(c[cfgIcon]) ?? p?.icon ?? 'apps',
      step: (c[cfgStep] as num?)?.toInt() ?? p?.step,
    );
  }

  bool get isBound => actionId != null;
  bool get isVolume => kind == DeckKind.volume || kind == DeckKind.appVolume;
}

String? _s(Object? v) => v is String && v.isNotEmpty ? v : null;

/// Novo botão criado pelo seletor.
GridItem newDeckItem({
  required String id,
  required String actionId,
  required String label,
  required String kind,
  required String icon,
  int? step,
}) =>
    GridItem(
      id: id,
      type: typeDeckAction,
      col: 0,
      row: 0,
      config: {
        cfgActionId: actionId,
        cfgLabel: label,
        cfgKind: kind,
        cfgIcon: icon,
        cfgStep: ?step,
      },
    );

/// Todo botão ocupa 1x1; reposiciona para as colunas do deck. Nada é perdido.
List<GridItem> normalizeDeck(List<GridItem> items, Orient o) {
  final ones = [for (final i in items) _one(i)];
  return reflow(ones, deckCols(o));
}

GridItem _one(GridItem i) => GridItem(
      id: i.id,
      type: i.type,
      col: i.col,
      row: i.row,
      config: i.config,
    );

/// Move limitando às bordas; empurra quem estiver no caminho.
List<GridItem>? moveButton(
  List<GridItem> items,
  String id,
  int col,
  int row,
  Orient o,
) =>
    moveItem(
      items,
      id,
      col.clamp(0, deckCols(o) - 1),
      row < 0 ? 0 : row,
      cols: deckCols(o),
      push: true,
    );

/// Acrescenta [item]; nulo se a grade estiver cheia.
List<GridItem>? addButton(List<GridItem> items, GridItem item, Orient o) {
  final next = addItem(items, item, cols: deckCols(o));
  return next.length == items.length ? null : next;
}

/// Guarda o `actionId` (e os metadados de fábrica) no botão [id].
List<GridItem> bindAction(List<GridItem> items, String id, String actionId) => [
      for (final i in items)
        i.id == id ? _bound(i, actionId) : i,
    ];

GridItem _bound(GridItem i, String actionId) {
  final b = DeckButton.of(i);
  return GridItem(
    id: i.id,
    type: i.type,
    col: i.col,
    row: i.row,
    config: {
      ...i.config,
      cfgActionId: actionId,
      cfgLabel: b.label,
      cfgKind: b.kind,
      cfgIcon: b.icon,
      if (b.step != null) cfgStep: b.step,
    },
  );
}

String newButtonId(List<GridItem> items) {
  final ids = items.map((i) => i.id).toSet();
  for (var n = 1;; n++) {
    final id = 'btn-$n';
    if (!ids.contains(id)) return id;
  }
}

/// Estado que o toque deve produzir; nulo se a ação não tem estado.
DeckState? predictPress(String kind, DeckState? now) {
  if (now == null) return null;
  return switch (kind) {
    // Fechado ou atrás: vem para a frente. Na frente: minimiza.
    DeckKind.app => DeckState(
      active: true,
      front: !(now.active && now.front),
      approval: now.approval,
    ),
    DeckKind.mute || DeckKind.micMute || DeckKind.a11y => DeckState(
      active: !now.active,
      approval: now.approval,
    ),
    DeckKind.mic => DeckState(active: true, approval: now.approval),
    _ => null,
  };
}

/// Escolha do usuário no seletor: o que criar no servidor e como rotular.
class PickedAction {
  const PickedAction({
    required this.item,
    required this.kind,
    required this.label,
    required this.icon,
    this.params,
    this.step,
  });

  final String item;
  final String kind;
  final String label;
  final String icon;
  final Map<String, String>? params;
  final int? step;
}

