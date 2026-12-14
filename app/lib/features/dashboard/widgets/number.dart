import 'package:material_ui/material_ui.dart';

import '../format.dart';
import 'widget_card.dart';

/// Número grande com unidade; nulo = indisponível.
class NumberWidget extends StatelessWidget {
  const NumberWidget({
    super.key,
    required this.title,
    required this.value,
    required this.unit,
    this.digits = 1,
    this.subtitle,
    this.child,
    this.alert,
  });

  final Color? alert;

  final String title;
  final double? value;
  final String unit;
  final int digits;
  final String? subtitle;

  /// Complemento abaixo do número (ex.: uma barra).
  final Widget? child;

  @override
  Widget build(BuildContext context) {
    final v = value;
    if (v == null) {
      return WidgetCard(title: title, child: const UnavailableText());
    }
    return WidgetCard(
      title: title,
      alert: alert,
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Flexible(
            child: FittedBox(
              fit: BoxFit.scaleDown,
              alignment: Alignment.centerLeft,
              child: Text.rich(
                TextSpan(
                  text: decimal(v, digits),
                  style: const TextStyle(
                    fontSize: 32,
                    fontWeight: FontWeight.w700,
                  ),
                  children: [
                    TextSpan(
                      text: ' $unit',
                      style: const TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
          ?child,
          if (subtitle != null) SubText(subtitle!),
        ],
      ),
    );
  }
}
