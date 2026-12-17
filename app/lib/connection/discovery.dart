import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:nsd/nsd.dart' as nsd;

const serviceType = '_painelpc._tcp';
const _lockChannel = MethodChannel('com.painelpc.app/multicast');

class DiscoveredServer {
  const DiscoveredServer({required this.host, required this.port, this.name});
  final String host;
  final int port;
  final String? name;
}

/// Um candidato por endereço: o PC pode anunciar também redes virtuais.
List<DiscoveredServer> serversOf(nsd.Service s) {
  final port = s.port;
  if (port == null) return const [];
  final ips = [for (final ip in s.addresses ?? const []) ip.address as String];
  if (ips.isEmpty && s.host != null) ips.add(s.host!);
  return [
    for (final ip in ips)
      if (ip.isNotEmpty) DiscoveredServer(host: ip, port: port, name: s.name),
  ];
}

/// Ponto de injeção do plugin e do canal nativo (testes usam fakes).
class DiscoveryBackend {
  const DiscoveryBackend({
    this.acquire = _acquire,
    this.release = _release,
    this.start = _start,
    this.stop = nsd.stopDiscovery,
  });
  final Future<void> Function() acquire;
  final Future<void> Function() release;
  final Future<nsd.Discovery> Function() start;
  final Future<void> Function(nsd.Discovery) stop;
}

// O MulticastLock só existe no Android; no iOS a chamada derrubaria a busca.
Future<void> _lock(String method) async {
  if (defaultTargetPlatform != TargetPlatform.android) return;
  await _lockChannel.invokeMethod<void>(method);
}

Future<void> _acquire() => _lock('acquire');
Future<void> _release() => _lock('release');
Future<nsd.Discovery> _start() =>
    nsd.startDiscovery(serviceType, ipLookupType: nsd.IpLookupType.any);

/// Descoberta mDNS de `_painelpc._tcp`. Adquire o MulticastLock ao começar e
/// libera ao cancelar a escuta (ou em erro). O resultado é só uma sugestão de
/// endereço: quem usa precisa ter um servidor já pareado
/// (`ServerConnection.useAddress`), pois a conexão exige a impressão digital.
Stream<DiscoveredServer> discover({
  DiscoveryBackend backend = const DiscoveryBackend(),
}) {
  late StreamController<DiscoveredServer> ctl;
  nsd.Discovery? discovery;
  var cancelled = false;
  var locked = false;

  Future<void> cleanup() async {
    final d = discovery;
    discovery = null;
    if (d != null) await _safe(() => backend.stop(d));
    if (locked) {
      locked = false;
      await _safe(backend.release);
    }
  }

  Future<void> begin() async {
    try {
      await backend.acquire();
      locked = true;
      final d = await backend.start();
      discovery = d;
      if (cancelled) return await cleanup();
      d.addServiceListener((service, status) {
        if (status != nsd.ServiceStatus.found || ctl.isClosed) return;
        serversOf(service).forEach(ctl.add);
      });
      d.services.expand(serversOf).forEach(ctl.add);
    } on Object catch (e) {
      await cleanup();
      if (!ctl.isClosed) ctl.addError(e);
    }
  }

  ctl = StreamController<DiscoveredServer>(
    onListen: () => unawaited(begin()),
    onCancel: () async {
      cancelled = true;
      await cleanup();
    },
  );
  return ctl.stream;
}

Future<void> _safe(Future<void> Function() f) async {
  try {
    await f();
  } on Object {
    // Limpeza best-effort.
  }
}
