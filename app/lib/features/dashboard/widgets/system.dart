import 'package:material_ui/material_ui.dart';

import '../../../protocol/messages.dart';
import '../format.dart';
import 'widget_card.dart';

const double _minListWidth = 160;
const double _maxListWidth = 420;
const double _listFont = 18;

/// Linhas que encolhem para caber no cartão, sem cortar.
class _Lines extends StatelessWidget {
  const _Lines(this.lines);
  final List<(String, String, Color?)> lines;

  Widget _row(String name, String value, Color? color) {
    final style = TextStyle(fontSize: _listFont, color: color);
    return Row(
      children: [
        Expanded(
          child: Text(
            name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: style,
          ),
        ),
        const SizedBox(width: 8),
        Text(value, style: style),
      ],
    );
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    // Cartão estreito usa a própria largura, para a letra não encolher.
    builder: (_, box) => FittedBox(
      fit: BoxFit.scaleDown,
      alignment: Alignment.topLeft,
      child: SizedBox(
        width: box.maxWidth.clamp(_minListWidth, _maxListWidth),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [for (final (n, v, c) in lines) _row(n, v, c)],
        ),
      ),
    ),
  );
}

String _named(ProcUse p) => p.count > 1 ? '${p.name} (${p.count})' : p.name;

Widget topWidget(List<ProcUse>? top) => WidgetCard(
  title: 'Processos mais pesados',
  child: top == null || top.isEmpty
      ? const UnavailableText()
      : _Lines([
          for (final p in top)
            (_named(p), '${decimal(p.cpu, 0)}% · ${formatGb(p.mem)}', null),
        ]),
);

Color? _level(int used, int total) =>
    total <= 0 ? null : alertFor(used / total);

Color? _wslAlert(Wsl? w) => switch (w?.state) {
  'running' => worstAlert(
    _level(w!.memUsed, w.memTotal),
    _level(w.swapUsed, w.swapTotal),
  ),
  'hung' => badColor,
  _ => null,
};

List<(String, String, Color?)> _wslLines(Wsl w) => [
  (
    'Memória',
    '${decimal(bytesToGb(w.memUsed), 1)}/${formatGb(w.memTotal)}',
    _level(w.memUsed, w.memTotal),
  ),
  (
    'Swap',
    '${decimal(bytesToGb(w.swapUsed), 1)}/${formatGb(w.swapTotal)}',
    _level(w.swapUsed, w.swapTotal),
  ),
  ('Disco livre', formatGb(w.diskFree), null),
  ('Ligado há', _uptime(w.uptimeS), null),
  for (final p in w.top) ('· ${_named(p)}', formatGb(p.mem), null),
];

String _uptime(int s) {
  final h = s ~/ 3600;
  final m = (s % 3600) ~/ 60;
  return h > 0 ? '$h h $m min' : '$m min';
}

Widget wslWidget(Wsl? w) => WidgetCard(
  title: 'WSL',
  alert: _wslAlert(w),
  child: switch (w?.state) {
    null => const UnavailableText(),
    'running' => _Lines(_wslLines(w!)),
    'stopped' => const _Lines([('Parado', '', null)]),
    _ => const _Lines([('Travado: não responde', '', badColor)]),
  },
);

Widget powerWidget(Power? p) {
  if (p == null) {
    return const WidgetCard(title: 'Energia', child: UnavailableText());
  }
  final w = p.watts;
  return WidgetCard(
    title: 'Energia',
    child: _Lines([
      (p.ac ? 'Na tomada' : 'Na bateria', '', p.ac ? null : warnColor),
      if (p.battery != null) ('Bateria', '${p.battery}%', null),
      if (w != null)
        (w < 0 ? 'Consumo' : 'Carregando', '${decimal(w.abs(), 1)} W', null),
    ]),
  );
}

Color? _heat(double? t) =>
    t == null ? null : alertFor(t / 100, warn: 0.8, bad: 0.9);

/// O Windows só informa a CPU com administrador: aí ela aparece como "—".
Widget tempWidget(MetricsMsg? m) {
  final cpu = m?.cpu.tempC;
  final gpu = m?.gpu?.tempC;
  String temp(double? v) => v == null ? '—' : formatTemp(v);
  return WidgetCard(
    title: 'Temperatura',
    alert: worstAlert(_heat(cpu), _heat(gpu)),
    child: _Lines([
      ('CPU', temp(cpu), _heat(cpu)),
      ('GPU', temp(gpu), _heat(gpu)),
    ]),
  );
}
