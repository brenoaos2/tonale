import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'settings.dart';

/// Deslocamento máximo, em dp, em cada eixo.
const double kMaxPixelShift = 3;
const Duration kPixelShiftStep = Duration(minutes: 1);

const List<Offset> _ring = [
  Offset(0, 0),
  Offset(2, 0),
  Offset(3, 2),
  Offset(1, 3),
  Offset(-1, 2),
  Offset(-3, 1),
  Offset(-2, -1),
  Offset(-1, -3),
  Offset(1, -2),
  Offset(3, -1),
];

/// Posição do conteúdo depois de [elapsed]: muda a cada minuto.
Offset pixelShiftFor(Duration elapsed) =>
    _ring[elapsed.inMinutes % _ring.length];

/// Proteção OLED: desloca o conteúdo alguns pixels de tempos em tempos.
class PixelShift extends ConsumerStatefulWidget {
  const PixelShift({super.key, required this.child});

  final Widget child;

  @override
  ConsumerState<PixelShift> createState() => _PixelShiftState();
}

class _PixelShiftState extends ConsumerState<PixelShift> {
  Timer? _timer;
  int _steps = 0;

  @override
  void initState() {
    super.initState();
    ref.listenManual(
      settingsProvider.select((s) => s.oledProtection),
      (_, on) => _schedule(on),
      fireImmediately: true,
    );
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  void _schedule(bool on) {
    _timer?.cancel();
    if (!on) return;
    _timer = Timer.periodic(kPixelShiftStep, (_) => setState(() => _steps++));
  }

  EdgeInsets _padding(bool on) {
    if (!on) return EdgeInsets.zero;
    final d = pixelShiftFor(kPixelShiftStep * _steps);
    return EdgeInsets.fromLTRB(
      kMaxPixelShift + d.dx,
      kMaxPixelShift + d.dy,
      kMaxPixelShift - d.dx,
      kMaxPixelShift - d.dy,
    );
  }

  @override
  Widget build(BuildContext context) {
    final on = ref.watch(settingsProvider.select((s) => s.oledProtection));
    return ColoredBox(
      // Mesma cor do fundo: sem moldura visível no tema claro.
      color: Theme.of(context).scaffoldBackgroundColor,
      child: Padding(padding: _padding(on), child: widget.child),
    );
  }
}
