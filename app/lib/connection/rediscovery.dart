import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'connection.dart';
import 'discovery.dart';
import 'lan_scan.dart';

typedef Discover = Stream<DiscoveredServer> Function();

final discoveryProvider = Provider<Discover>((_) => discover);
final lanScanProvider = Provider<LanScan>((_) => scanLan);

/// Tempo dado ao mDNS antes de varrer a rede, e intervalo entre varreduras.
const Duration scanDelay = Duration(seconds: 6);
const Duration scanEvery = Duration(seconds: 30);

/// Enquanto a conexão está caindo, procura o servidor pareado por mDNS e, se
/// isso não bastar, varrendo a rede (o IP do PC pode ter mudado). `useAddress`
/// só aceita quem tem o certificado pinado, então um anúncio falso não recebe a
/// credencial.
final rediscoveryProvider = Provider<void>((ref) {
  final conn = ref.watch(serverConnectionProvider);
  final status = ref.watch(connStateProvider).value ?? conn.current;
  if (status != ConnState.reconnecting) return;
  final sub = ref
      .watch(discoveryProvider)()
      .asyncMap((s) => conn.useAddress(s.host, port: s.port))
      .listen((_) {}, onError: (_) {});
  final scan = ref.watch(lanScanProvider);
  var alive = true;
  Timer? timer;
  Future<void> sweep() async {
    await _sweep(conn, scan, () => alive);
    if (alive) timer = Timer(scanEvery, sweep);
  }

  timer = Timer(scanDelay, sweep);
  ref.onDispose(() {
    alive = false;
    timer?.cancel();
    unawaited(sub.cancel());
  });
});

Future<void> _sweep(
  ServerConnection conn,
  LanScan scan,
  bool Function() alive,
) async {
  final rec = await conn.store.load();
  if (rec == null || !alive()) return;
  try {
    await for (final host in scan(rec.port)) {
      if (!alive() || await conn.useAddress(host)) return;
    }
  } on Exception {
    // Sem rede agora: a próxima varredura tenta de novo.
  }
}
