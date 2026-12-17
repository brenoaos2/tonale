import 'package:material_ui/material_ui.dart';

import '../dashboard_constants.dart';
import '../format.dart';

/// Moldura comum: título pequeno em cima, conteúdo embaixo.
class WidgetCard extends StatelessWidget {
  const WidgetCard({
    super.key,
    required this.title,
    required this.child,
    this.alert,
    this.action,
  });

  /// Cor da borda quando o cartão pede atenção.
  final Color? alert;

  final String title;
  final Widget child;

  /// Ícone pequeno no canto superior direito, ao lado do título.
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return DecoratedBox(
      decoration: BoxDecoration(
        color: theme.cardColor,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(
          color: alert ?? theme.colorScheme.onSurface.withValues(alpha: 0.12),
          width: alert == null ? 1 : 2,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    title.toUpperCase(),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontSize: kMinFontSize,
                      letterSpacing: 0.6,
                      color: theme.colorScheme.onSurface.withValues(alpha: 0.7),
                    ),
                  ),
                ),
                ?action,
              ],
            ),
            Expanded(child: child),
          ],
        ),
      ),
    );
  }
}

/// Texto de aviso (ex.: "indisponível", "sem GPU NVIDIA") no lugar do dado.
class UnavailableText extends StatelessWidget {
  const UnavailableText([this.text = unavailableText, Key? key])
    : super(key: key);

  final String text;

  @override
  Widget build(BuildContext context) => Center(
    child: Text(
      text,
      textAlign: TextAlign.center,
      style: TextStyle(
        fontSize: kMinFontSize + 2,
        color: Theme.of(context).colorScheme.onSurface.withValues(alpha: 0.7),
      ),
    ),
  );
}

/// Texto de apoio (subtítulo) com a fonte mínima.
class SubText extends StatelessWidget {
  const SubText(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) => Text(
    text,
    maxLines: 1,
    overflow: TextOverflow.ellipsis,
    style: TextStyle(
      fontSize: kMinFontSize,
      color: Theme.of(context).colorScheme.onSurface.withValues(alpha: 0.7),
    ),
  );
}
