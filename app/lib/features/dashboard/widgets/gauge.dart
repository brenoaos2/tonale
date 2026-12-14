import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import '../format.dart';
import 'widget_card.dart';

/// Medidor circular; [fraction] de 0 a 1, nulo = indisponível.
class Gauge extends StatelessWidget {
  const Gauge({
    super.key,
    required this.title,
    required this.fraction,
    this.subtitle,
    this.color,
    this.alert,
  });

  final Color? alert;

  final String title;
  final double? fraction;
  final String? subtitle;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final f = fraction;
    if (f == null) {
      return WidgetCard(title: title, child: const UnavailableText());
    }
    final theme = Theme.of(context);
    final arc = alert ?? color ?? theme.colorScheme.primary;
    return WidgetCard(
      title: title,
      alert: alert,
      child: Column(
        children: [
          Expanded(
            child: Center(
              child: AspectRatio(
                aspectRatio: 1,
                child: CustomPaint(
                  painter: GaugePainter(
                    fraction: f,
                    color: arc,
                    track: theme.colorScheme.onSurface.withValues(alpha: 0.15),
                  ),
                  // O número fica dentro do círculo, mesmo em cartão baixo.
                  child: Center(
                    child: FractionallySizedBox(
                      widthFactor: 0.6,
                      heightFactor: 0.45,
                      child: FittedBox(
                        fit: BoxFit.scaleDown,
                        child: Text(
                          formatPercent(f * 100),
                          style: const TextStyle(
                            fontSize: 28,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
          if (subtitle != null) SubText(subtitle!),
        ],
      ),
    );
  }
}

class GaugePainter extends CustomPainter {
  GaugePainter({
    required this.fraction,
    required this.color,
    required this.track,
  });

  final double fraction;
  final Color color;
  final Color track;

  static const double _stroke = 8;

  @override
  void paint(Canvas canvas, Size size) {
    final d = math.min(size.width, size.height) - _stroke;
    if (d <= 0) return;
    final rect = Rect.fromCenter(
      center: size.center(Offset.zero),
      width: d,
      height: d,
    );
    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = _stroke
      ..strokeCap = StrokeCap.round;
    canvas.drawArc(rect, 0, math.pi * 2, false, paint..color = track);
    final sweep = math.pi * 2 * fraction.clamp(0.0, 1.0);
    canvas.drawArc(rect, -math.pi / 2, sweep, false, paint..color = color);
  }

  @override
  bool shouldRepaint(GaugePainter old) =>
      old.fraction != fraction || old.color != color || old.track != track;
}
