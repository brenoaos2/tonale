import 'package:material_ui/material_ui.dart';

import 'widget_card.dart';

/// Barra de progresso fina; [fraction] de 0 a 1, nulo = indisponível.
class BarWidget extends StatelessWidget {
  const BarWidget({super.key, required this.fraction, this.color});

  final double? fraction;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final f = fraction;
    final theme = Theme.of(context);
    if (f == null) return const SubText('indisponível');
    return ClipRRect(
      borderRadius: BorderRadius.circular(4),
      child: LinearProgressIndicator(
        value: f.clamp(0.0, 1.0),
        minHeight: 8,
        color: color ?? theme.colorScheme.primary,
        backgroundColor: theme.colorScheme.onSurface.withValues(alpha: 0.15),
      ),
    );
  }
}
