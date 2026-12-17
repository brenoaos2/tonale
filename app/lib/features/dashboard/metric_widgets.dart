import 'package:material_ui/material_ui.dart';

import '../../layout/layout_model.dart';
import '../../protocol/messages.dart';
import 'format.dart';
import 'metrics_feed.dart';
import 'speed_test.dart';
import 'widgets/bar.dart';
import 'widgets/gauge.dart';
import 'widgets/line_chart.dart';
import 'widgets/number.dart';
import 'widgets/system.dart';
import 'widgets/widget_card.dart';

/// Tipos que o dashboard sabe desenhar, com rótulo e tamanho inicial
/// (em colunas x linhas) ao adicionar.
class DashboardKind {
  const DashboardKind(this.type, this.label, this.colSpan, this.rowSpan);

  final String type;
  final String label;
  final int colSpan;
  final int rowSpan;
}

const List<DashboardKind> dashboardKinds = [
  DashboardKind(typeGaugeCpu, 'CPU (medidor)', 3, 2),
  DashboardKind(typeGaugeGpu, 'GPU (medidor)', 3, 2),
  DashboardKind(typeRam, 'RAM', 3, 2),
  DashboardKind(typeChartCpu, 'CPU (gráfico)', 6, 2),
  DashboardKind(typeDisk, 'Disco', 3, 2),
  DashboardKind(typeNet, 'Rede', 3, 2),
  DashboardKind(typeSpeed, 'Internet (teste de velocidade)', 6, 2),
  DashboardKind(typeCores, 'Núcleos', 6, 2),
  DashboardKind(typeTop, 'Processos mais pesados', 6, 3),
  DashboardKind(typeWsl, 'WSL', 6, 3),
  DashboardKind(typePower, 'Energia', 3, 2),
  DashboardKind(typeTemp, 'Temperatura', 3, 2),
];

DashboardKind? kindOf(String type) {
  for (final k in dashboardKinds) {
    if (k.type == type) return k;
  }
  return null;
}

/// Constrói o widget do [type] a partir das métricas (nulas = indisponível).
Widget buildMetricWidget(String type, MetricsView view) {
  final m = view.last;
  return switch (type) {
    typeGaugeCpu => _cpuGauge(m?.cpu),
    typeGaugeGpu => _gpuGauge(m),
    typeRam => _ram(m?.ram),
    typeChartCpu => LineChartWidget(
      title: 'CPU · últimos 60 s',
      values: view.cpuHistory,
    ),
    typeDisk => _disk(m?.disk),
    typeNet => _net(m?.net),
    typeSpeed => const SpeedTestWidget(),
    typeCores => _cores(m?.cpu),
    typeTop => topWidget(m?.top),
    typeWsl => wslWidget(m?.wsl),
    typePower => powerWidget(m?.power),
    typeTemp => tempWidget(m),
    _ => WidgetCard(
      title: type,
      child: const UnavailableText('tipo desconhecido'),
    ),
  };
}

Widget _cpuGauge(Cpu? cpu) {
  final temp = cpu?.tempC;
  return Gauge(
    title: 'CPU',
    fraction: cpu == null ? null : cpu.usage / 100,
    alert: cpu == null ? null : alertFor(cpu.usage / 100),
    subtitle: temp == null ? null : formatTemp(temp),
  );
}

Widget _gpuGauge(MetricsMsg? m) {
  if (m == null) return const Gauge(title: 'GPU', fraction: null);
  final gpu = m.gpu;
  if (gpu == null) {
    return const WidgetCard(
      title: 'GPU',
      child: UnavailableText('sem GPU NVIDIA'),
    );
  }
  return Gauge(
    title: 'GPU',
    fraction: gpu.usage / 100,
    alert: alertFor(gpu.usage / 100),
    color: const Color(0xFFF72585),
    subtitle:
        '${formatTemp(gpu.tempC)} · VRAM ${decimal(bytesToGb(gpu.vramUsedB), 1)}/${formatGb(gpu.vramTotalB)}',
  );
}

Widget _ram(Ram? ram) {
  if (ram == null || ram.totalB <= 0) {
    return const NumberWidget(title: 'RAM', value: null, unit: 'GB');
  }
  return NumberWidget(
    title: 'RAM',
    value: bytesToGb(ram.usedB),
    unit: 'GB',
    subtitle: 'de ${formatGb(ram.totalB)}',
    alert: alertFor(ram.usedB / ram.totalB),
    child: BarWidget(fraction: ram.usedB / ram.totalB),
  );
}

Widget _disk(Disk? d) => NumberWidget(
  title: 'Disco ↓',
  value: d == null ? null : bpsToMBps(d.readBps),
  unit: 'MB/s',
  subtitle: d == null ? null : 'escrita ${formatMBps(d.writeBps)}',
);

Widget _net(Net? n) => NumberWidget(
  title: 'Rede ↓',
  value: n == null ? null : bpsToMbps(n.rxBps),
  unit: 'Mb/s',
  subtitle: n == null ? null : 'envio ${formatMbps(n.txBps)}',
);

Widget _cores(Cpu? cpu) {
  if (cpu == null) {
    return const WidgetCard(title: 'Núcleos', child: UnavailableText());
  }
  return WidgetCard(
    title: 'Núcleos',
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        for (final u in cpu.perCore)
          Expanded(
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 6),
              child: _CoreBar(fraction: u / 100),
            ),
          ),
      ],
    ),
  );
}

class _CoreBar extends StatelessWidget {
  const _CoreBar({required this.fraction});

  final double fraction;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Align(
      alignment: Alignment.bottomCenter,
      child: FractionallySizedBox(
        heightFactor: fraction.clamp(0.04, 1.0),
        widthFactor: 1,
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: theme.colorScheme.primary,
            borderRadius: BorderRadius.circular(3),
          ),
        ),
      ),
    );
  }
}
