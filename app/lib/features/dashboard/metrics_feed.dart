import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../app_shell.dart';
import '../../connection/connection.dart';
import '../../protocol/messages.dart';
import '../settings/settings.dart';
import 'history_buffer.dart';

/// Frequência de métricas pedida ao servidor (0,5 a 5 Hz, dos ajustes).
final metricsHzProvider = Provider<double>(
  (ref) => ref.watch(settingsProvider.select((s) => s.hz)),
);

/// Última amostra e histórico do uso da CPU.
class MetricsView {
  const MetricsView({this.last, this.cpuHistory = const []});

  final MetricsMsg? last;
  final List<double?> cpuHistory;
}

/// Assina `metrics` só enquanto a aba do dashboard está visível e o app em
/// primeiro plano; ao esconder, cancela a assinatura.
class MetricsFeed extends Notifier<MetricsView> {
  MetricsMsg? _last;
  final HistoryBuffer _cpu = HistoryBuffer();

  @override
  MetricsView build() {
    // Mudar a taxa refaz a assinatura.
    final hz = ref.watch(metricsHzProvider);
    if (ref.watch(tabVisibleProvider(tabDashboard))) _attach(hz);
    return _view();
  }

  void _attach(double hz) {
    final conn = ref.read(serverConnectionProvider);
    final sub = conn.metrics.listen(_onMetrics);
    unawaited(conn.subscribe(topicMetrics, hz: hz));
    ref.onDispose(() {
      unawaited(sub.cancel());
      unawaited(conn.unsubscribe(topicMetrics));
    });
  }

  void _onMetrics(MetricsMsg m) {
    _last = m;
    _cpu.add(m.cpu.usage / 100);
    state = _view();
  }

  MetricsView _view() => MetricsView(last: _last, cpuHistory: _cpu.values);
}

final metricsFeedProvider = NotifierProvider<MetricsFeed, MetricsView>(
  MetricsFeed.new,
);
