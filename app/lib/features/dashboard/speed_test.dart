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

/// Widget "Internet": mede a cada [speedEvery] ou ao tocar nele.
class SpeedTestWidget extends ConsumerWidget {
  const SpeedTestWidget({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(speedTestProvider);
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: ref.read(speedTestProvider.notifier).run,
      child: WidgetCard(
        title: 'Internet',
        action: state.running
            ? const SizedBox.square(
                dimension: kMinFontSize + 4,
                child: CircularProgressIndicator(
                  strokeWidth: 2,
                  semanticsLabel: 'Medindo',
                ),
              )
            : const Icon(
                Icons.refresh,
                size: kMinFontSize + 6,
                semanticLabel: 'Testar agora',
              ),
        child: LayoutBuilder(builder: (_, box) => _body(state, box)),
      ),
    );
  }

  Widget _body(SpeedState state, BoxConstraints box) {
    final r = state.result;
    String mbps(double? v) =>
        v == null ? '—' : v.toStringAsFixed(v < 100 ? 1 : 0);
    String two(int n) => n.toString().padLeft(2, '0');
    // No cartão estreito só cabe o horário; o ping fica para o largo.
    final ping = r == null || box.maxWidth < 240
        ? ''
        : 'ping ${r.pingMs} ms · ';
    final note = state.running
        ? 'medindo…'
        : state.failed
        ? 'o teste falhou'
        : r == null
        ? 'toque para medir'
        : '$ping${two(r.at.hour)}:${two(r.at.minute)}';
    final down = '↓ ${mbps(r?.downMbps)}';
    final up = '↑ ${mbps(r?.upMbps)}';
    // Cartão largo: lado a lado; estreito: um embaixo do outro.
    final wide = box.maxWidth > box.maxHeight * 2.6;
    return Column(
      children: [
        Expanded(
          child: AnimatedOpacity(
            opacity: state.running ? 0.35 : 1,
            duration: const Duration(milliseconds: 200),
            child: SizedBox(
              width: double.infinity,
              child: FittedBox(
                child: Text(
                  wide ? '$down   $up' : '$down\n$up',
                  textAlign: TextAlign.center,
                  style: const TextStyle(
                    fontWeight: FontWeight.w600,
                    height: 1.1,
                  ),
                ),
              ),
            ),
          ),
        ),
        Text(
          'Mb/s · $note',
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: const TextStyle(fontSize: kMinFontSize),
        ),
      ],
    );
  }
}
