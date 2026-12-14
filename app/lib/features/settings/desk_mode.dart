import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:wakelock_plus/wakelock_plus.dart';

import 'settings.dart';

/// Camada preta do escurecimento (não mexe no brilho do sistema).
const Key dimOverlayKey = Key('desk.dim');
const Color _dimColor = Color(0xE0000000);

/// Efeitos no aparelho; os testes trocam por um falso.
abstract class ScreenPort {
  Future<void> keepAwake(bool on);
  Future<void> immersive(bool on);
}

class DeviceScreen implements ScreenPort {
  const DeviceScreen();

  @override
  Future<void> keepAwake(bool on) => WakelockPlus.toggle(enable: on);

  @override
  Future<void> immersive(bool on) => SystemChrome.setEnabledSystemUIMode(
    on ? SystemUiMode.immersiveSticky : SystemUiMode.edgeToEdge,
  );
}

final screenPortProvider = Provider<ScreenPort>((_) => const DeviceScreen());

/// Modo mesa: tela sempre ligada, sem barras do sistema, e escurecida depois
/// de um tempo sem toque. O toque que acorda não chega ao que está por baixo.
class DeskMode extends ConsumerStatefulWidget {
  const DeskMode({super.key, required this.child});

  final Widget child;

  @override
  ConsumerState<DeskMode> createState() => _DeskModeState();
}

typedef _Config = ({bool on, int minutes});

class _DeskModeState extends ConsumerState<DeskMode> {
  Timer? _timer;
  bool _dimmed = false;
  _Config _config = (on: false, minutes: 0);

  @override
  void initState() {
    super.initState();
    ref.listenManual(
      settingsProvider.select((s) => (on: s.deskMode, minutes: s.dimMinutes)),
      (_, next) => _apply(next),
      fireImmediately: true,
    );
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  void _apply(_Config next) {
    final toggled = next.on != _config.on;
    _config = next;
    if (toggled) unawaited(_screen(next.on));
    _wake();
  }

  Future<void> _screen(bool on) async {
    final port = ref.read(screenPortProvider);
    try {
      await port.keepAwake(on);
      await port.immersive(on);
    } on Object catch (e) {
      debugPrint('modo mesa indisponível: $e');
    }
  }

  void _restartTimer() {
    _timer?.cancel();
    if (!_config.on) return;
    _timer = Timer(Duration(minutes: _config.minutes), () => _dim(true));
  }

  void _dim(bool value) {
    if (mounted && _dimmed != value) setState(() => _dimmed = value);
  }

  void _wake() {
    _restartTimer();
    _dim(false);
  }

  @override
  Widget build(BuildContext context) => Listener(
    behavior: HitTestBehavior.translucent,
    onPointerDown: (_) => _restartTimer(),
    child: Stack(
      textDirection: TextDirection.ltr,
      fit: StackFit.expand,
      children: [
        widget.child,
        if (_dimmed)
          Listener(
            key: dimOverlayKey,
            behavior: HitTestBehavior.opaque,
            onPointerDown: (_) => _wake(),
            child: const ColoredBox(color: _dimColor),
          ),
      ],
    ),
  );
}
