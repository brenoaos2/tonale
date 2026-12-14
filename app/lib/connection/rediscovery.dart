import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'connection.dart';
import 'discovery.dart';

typedef Discover = Stream<DiscoveredServer> Function();

final discoveryProvider = Provider<Discover>((_) => discover);

/// Enquanto a conexão está caindo, procura o servidor pareado por mDNS (o IP
/// do PC pode ter mudado). `useAddress` só aceita quem tem o certificado
/// pinado, então um anúncio falso não recebe a credencial.
final rediscoveryProvider = Provider<void>((ref) {
  final conn = ref.watch(serverConnectionProvider);
  final status = ref.watch(connStateProvider).value ?? conn.current;
  if (status != ConnState.reconnecting) return;
  final sub = ref
      .watch(discoveryProvider)()
      .asyncMap((s) => conn.useAddress(s.host, port: s.port))
      .listen((_) {}, onError: (_) {});
  ref.onDispose(() => unawaited(sub.cancel()));
});
