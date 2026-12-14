import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';

import 'deck_constants.dart';
import 'deck_model.dart';
import 'deck_state.dart';

const Map<String, IconData> _icons = {
  'accessibility': Icons.accessibility_new,
  'mic': Icons.mic,
  'mic_off': Icons.mic_off,
  'power': Icons.power_settings_new,
  'restart': Icons.restart_alt,
  'wsl': Icons.terminal,
  'volume_up': Icons.volume_up,
  'volume_down': Icons.volume_down,
  'volume_off': Icons.volume_off,
  'tune': Icons.tune,
  'play_pause': Icons.play_arrow,
  'skip_next': Icons.skip_next,
  'skip_previous': Icons.skip_previous,
  'link': Icons.link,
  'keyboard': Icons.keyboard,
  'terminal': Icons.terminal,
  'apps': Icons.apps,
};

IconData iconFor(String name) => _icons[name] ?? Icons.touch_app;

/// Texto de estado mostrado abaixo do rótulo; nulo = nada a avisar.
String? statusText(BtnStatus s, String? notice) => switch (s) {
      BtnStatus.pending => DeckText.waitingApproval,
      BtnStatus.rejected => DeckText.rejected,
      BtnStatus.unavailable => DeckText.unavailable,
      BtnStatus.missing => DeckText.missing,
      _ => notice,
    };

bool _blocked(BtnStatus s) =>
    s != BtnStatus.idle && s != BtnStatus.active;

/// Botão do deck: ícone e rótulo; destaque quando ativo.
class DeckButtonView extends StatelessWidget {
  const DeckButtonView({
    super.key,
    required this.button,
    required this.status,
    this.notice,
    this.appIcon,
    this.busy = false,
    this.background = false,
    this.flashing = false,
    this.editing = false,
    this.onTap,
    this.onRemove,
  });

  final DeckButton button;
  final BtnStatus status;
  final String? notice;

  /// PNG do app; com ele o botão dispensa o rótulo.
  final Uint8List? appIcon;
  final bool busy;

  /// App aberto, mas atrás de outras janelas.
  final bool background;
  final bool flashing;
  final bool editing;
  final VoidCallback? onTap;
  final VoidCallback? onRemove;

  bool get _highlight =>
      flashing ||
      (status == BtnStatus.active && !button.isVolume && !background);

  Color _fill(ColorScheme s) {
    if (_highlight) return s.primaryContainer;
    return background ? s.surfaceContainerHighest : s.surfaceContainerHigh;
  }

  Color _border(ColorScheme s) {
    if (_highlight) return s.primary;
    return background ? s.outline : Colors.transparent;
  }
  bool get _canRemove =>
      editing || status == BtnStatus.rejected || status == BtnStatus.missing;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final text = statusText(status, notice);
    final blocked = _blocked(status) && !editing;
    return Stack(
      children: [
        Positioned.fill(child: _face(scheme, text, blocked)),
        if (_canRemove && onRemove != null)
          Positioned(top: 0, right: 0, child: _removeButton()),
      ],
    );
  }

  Widget _face(ColorScheme scheme, String? text, bool blocked) => Semantics(
        button: true,
        selected: _highlight,
        label: button.label,
        child: Material(
          color: _fill(scheme),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(14),
            side: BorderSide(
              color: _border(scheme),
              width: 2,
            ),
          ),
          child: InkWell(
            borderRadius: BorderRadius.circular(14),
            onTap: editing || busy ? null : onTap,
            child: Opacity(
              opacity: blocked ? 0.55 : 1,
              child: _content(scheme, text),
            ),
          ),
        ),
      );

  Widget _content(ColorScheme scheme, String? text) => Padding(
        padding: const EdgeInsets.all(6),
        child: FittedBox(
          fit: BoxFit.scaleDown,
          child: SizedBox(
            width: 110,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
            ..._symbol(),
            if (text != null)
              Text(
                text,
                maxLines: 3,
                textAlign: TextAlign.center,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(fontSize: 12, color: scheme.error),
              ),
          ],
            ),
          ),
        ),
      );

  /// Ícone do app sozinho, ou desenho genérico com o rótulo.
  List<Widget> _symbol() {
    final png = appIcon;
    if (png != null) {
      return [
        Image.memory(
          png,
          width: 52,
          height: 52,
          fit: BoxFit.contain,
          filterQuality: FilterQuality.medium,
          gaplessPlayback: true,
          errorBuilder: (_, _, _) => Text(button.label),
        ),
      ];
    }
    return [
      Icon(iconFor(button.icon), size: 30),
      const SizedBox(height: 4),
      Text(
        button.label,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        textAlign: TextAlign.center,
        style: const TextStyle(fontSize: kDeckMinFont),
      ),
    ];
  }

  Widget _removeButton() => IconButton(
        tooltip: 'Remover botão',
        constraints: const BoxConstraints(
          minWidth: kDeckMinTouch,
          minHeight: kDeckMinTouch,
        ),
        iconSize: 20,
        onPressed: onRemove,
        icon: const Icon(Icons.close),
      );
}
