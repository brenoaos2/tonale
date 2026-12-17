import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../connection/connection.dart';
import '../../connection/server_request.dart';
import 'dashboard_constants.dart';
import 'widgets/widget_card.dart';

/// Intervalo do teste automático. Cada teste consome cerca de 70 MB, por isso
/// ele não segue a frequência de atualização das métricas.
const Duration speedEvery = Duration(hours: 1);

/// Resultado de um teste de velocidade feito pelo computador.
class SpeedResult {
  const SpeedResult(this.downMbps, this.upMbps, this.pingMs, this.at);

  factory SpeedResult.fromJson(Map<String, dynamic> j) => SpeedResult(
    (j['downMbps'] as num).toDouble(),
    (j['upMbps'] as num).toDouble(),
    j['pingMs'] as int,
    DateTime.fromMillisecondsSinceEpoch(j['at'] as int),
  );

  final double downMbps;
  final double upMbps;
  final int pingMs;
  final DateTime at;
}

class SpeedState {
  const SpeedState({this.result, this.running = false, this.failed = false});
  final SpeedResult? result;
  final bool running;
  final bool failed;
}

/// Pede ao computador o último resultado (`GET`) ou um novo teste (`POST`).
typedef SpeedFetch = Future<SpeedResult?> Function(String method);

final speedFetchProvider = Provider<SpeedFetch>((ref) {
  return (method) => serverRequest(
    ref.read(serverStoreProvider),
    method,
    '/app/speedtest',
    wait: const Duration(seconds: 60),
    (r) async {
      if (r.statusCode == 204) return null;
      final body = await utf8.decodeStream(r);
      return SpeedResult.fromJson(jsonDecode(body) as Map<String, dynamic>);
    },
  );
});

class SpeedTest extends Notifier<SpeedState> {
  @override
  SpeedState build() {
    // Só mede sozinho enquanto o widget está no painel.
    final timer = Timer.periodic(speedEvery, (_) => unawaited(run()));
    ref.onDispose(timer.cancel);
    unawaited(_start());
    return const SpeedState();
  }

  /// Mostra o último resultado do computador e mede se ele estiver velho.
  Future<void> _start() async {
    await _request('GET');
    if (!ref.mounted) return;
    final at = state.result?.at;
    if (at == null || DateTime.now().difference(at) >= speedEvery) await run();
  }

  Future<void> run() async {
    if (state.running) return;
    state = SpeedState(result: state.result, running: true);
    await _request('POST');
  }

  Future<void> _request(String method) async {
    try {
      final result = await ref.read(speedFetchProvider)(method);
      if (!ref.mounted) return;
      if (method == 'GET' && state.running) return;
      state = SpeedState(result: result ?? state.result);
    } on Object {
      // Sem resultado anterior para buscar não é erro; falha do teste é.
      if (method == 'GET' || !ref.mounted) return;
      state = SpeedState(result: state.result, failed: true);
    }
  }
}

final speedTestProvider = NotifierProvider.autoDispose<SpeedTest, SpeedState>(
  SpeedTest.new,
);

/// Widget "Internet": mede a cada [speedEvery] ou ao tocar no botão.
class SpeedTestWidget extends ConsumerWidget {
  const SpeedTestWidget({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(speedTestProvider);
    return WidgetCard(
      title: 'Internet',
      child: Row(
        children: [
          Expanded(child: FittedBox(child: _values(state))),
          const SizedBox(width: 8),
          FilledButton(
            onPressed: state.running
                ? null
                : ref.read(speedTestProvider.notifier).run,
            child: Text(state.running ? 'Medindo…' : 'Testar'),
          ),
        ],
      ),
    );
  }

  Widget _values(SpeedState state) {
    final r = state.result;
    String mbps(double v) => v.toStringAsFixed(v < 100 ? 1 : 0);
    String two(int n) => n.toString().padLeft(2, '0');
    final note = state.failed
        ? 'O teste falhou'
        : r == null
        ? 'Toque em Testar'
        : 'ping ${r.pingMs} ms · ${two(r.at.hour)}:${two(r.at.minute)}';
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          r == null
              ? '↓ —   ↑ —'
              : '↓ ${mbps(r.downMbps)}   ↑ ${mbps(r.upMbps)}',
          style: const TextStyle(fontSize: 26, fontWeight: FontWeight.w600),
        ),
        Text('Mb/s · $note', style: const TextStyle(fontSize: kMinFontSize)),
      ],
    );
  }
}
