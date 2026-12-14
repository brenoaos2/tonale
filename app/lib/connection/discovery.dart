import 'dart:async';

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

DiscoveredServer? _toServer(nsd.Service s) {
  final port = s.port;
  if (port == null) return null;
  final addrs = s.addresses;
  final ip = (addrs != null && addrs.isNotEmpty) ? addrs.first.address : s.host;
  if (ip == null || ip.isEmpty) return null;
  return DiscoveredServer(host: ip, port: port, name: s.name);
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

Future<void> _acquire() => _lockChannel.invokeMethod<void>('acquire');
Future<void> _release() => _lockChannel.invokeMethod<void>('release');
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
        final found = status == nsd.ServiceStatus.found ? _toServer(service) : null;
        if (found != null && !ctl.isClosed) ctl.add(found);
      });
      d.services.map(_toServer).whereType<DiscoveredServer>().forEach(ctl.add);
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
