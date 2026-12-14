import 'package:material_ui/material_ui.dart';

/// Formatação PT-BR: vírgula decimal e unidades curtas.
String decimal(double v, int digits) =>
    v.toStringAsFixed(digits).replaceAll('.', ',');

const Color warnColor = Color(0xFFFBBF24);
const Color badColor = Color(0xFFFF6B6B);

/// Amarelo a partir de [warn], vermelho a partir de [bad]; fração de 0 a 1.
Color? alertFor(double fraction, {double warn = 0.8, double bad = 0.92}) {
  if (fraction >= bad) return badColor;
  return fraction >= warn ? warnColor : null;
}

/// O pior de dois alertas.
Color? worstAlert(Color? a, Color? b) =>
    a == badColor || b == badColor ? badColor : a ?? b;

const String unavailableText = 'indisponível';

String formatPercent(double v) => '${decimal(v, 0)}%';

String formatTemp(double v) => '${decimal(v, 0)} °C';

const double _gib = 1024 * 1024 * 1024;

/// Bytes em GB (base 1024), uma casa decimal.
String formatGb(int bytes) => '${decimal(bytes / _gib, 1)} GB';

double bytesToGb(int bytes) => bytes / _gib;

/// Bytes por segundo em MB/s.
double bpsToMBps(int bps) => bps / 1e6;

/// Bytes por segundo em Mb/s (megabits).
double bpsToMbps(int bps) => bps * 8 / 1e6;

String formatMBps(int bps) => '${_rate(bpsToMBps(bps))} MB/s';

String formatMbps(int bps) => '${_rate(bpsToMbps(bps))} Mb/s';

String _rate(double v) => decimal(v, v < 10 ? 1 : 0);
