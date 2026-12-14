import 'package:material_ui/material_ui.dart';

import 'widget_card.dart';

/// Gráfico de linha do histórico; [values] de 0 a 1 (nulo = lacuna).
/// Sem nenhum ponto válido mostra "indisponível".
class LineChartWidget extends StatelessWidget {
  const LineChartWidget({
    super.key,
    required this.title,
    required this.values,
    this.color,
  });

  final String title;
  final List<double?> values;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    if (values.every((v) => v == null)) {
      return WidgetCard(title: title, child: const UnavailableText());
    }
    final theme = Theme.of(context);
    return WidgetCard(
      title: title,
      child: Padding(
        padding: const EdgeInsets.only(top: 6),
        child: SizedBox.expand(
          child: CustomPaint(
            painter: LinePainter(
              values: values,
              color: color ?? theme.colorScheme.primary,
            ),
          ),
        ),
      ),
    );
  }
}

class LinePainter extends CustomPainter {
  LinePainter({required this.values, required this.color});

  final List<double?> values;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final n = values.length;
    if (n < 2) return;
    final path = _linePath(size);
    canvas.drawPath(
      path,
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2
        ..strokeJoin = StrokeJoin.round
        ..color = color,
    );
  }

  Path _linePath(Size size) {
    final path = Path();
    var pen = false;
    for (var i = 0; i < values.length; i++) {
      final v = values[i];
      if (v == null) {
        pen = false;
        continue;
      }
      final x = size.width * i / (values.length - 1);
      final y = size.height * (1 - v.clamp(0.0, 1.0));
      pen ? path.lineTo(x, y) : path.moveTo(x, y);
      pen = true;
    }
    return path;
  }

  @override
  bool shouldRepaint(LinePainter old) =>
      old.values != values || old.color != color;
}
