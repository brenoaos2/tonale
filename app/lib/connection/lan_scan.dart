import 'dart:io';

/// Procura na rede local quem responde em [port], para quando o mDNS não acha o
/// PC depois de o IP mudar. Só sugere endereços: a conexão continua exigindo a
/// impressão digital guardada.
typedef LanScan = Stream<String> Function(int port);

typedef Probe = Future<bool> Function(String host, int port);

const int _batch = 32;

Future<bool> tcpProbe(String host, int port) async {
  try {
    final s = await Socket.connect(
      host,
      port,
      timeout: const Duration(milliseconds: 500),
    );
    s.destroy();
    return true;
  } on Exception {
    return false;
  }
}

Future<List<String>> localAddresses() async => [
  for (final i in await NetworkInterface.list(type: InternetAddressType.IPv4))
    if (isLocalNetwork(i.name))
      for (final a in i.addresses)
        if (!a.isLoopback) a.address,
];

/// Só Wi-Fi e cabo: a rede de dados móveis não é varrida.
/// No iOS o Wi-Fi é `en0`; o celular (`pdp_ip`) fica de fora.
bool isLocalNetwork(String name) =>
    name.startsWith('wlan') || name.startsWith('eth') || name.startsWith('en');

/// Os outros 253 endereços de cada rede /24 em que o celular está.
List<String> neighbours(List<String> own) {
  final nets = {for (final ip in own) ip.substring(0, ip.lastIndexOf('.'))};
  return [
    for (final net in nets)
      for (var n = 1; n < 255; n++)
        if (!own.contains('$net.$n')) '$net.$n',
  ];
}

Stream<String> scanHosts(List<String> hosts, int port, Probe probe) async* {
  for (var i = 0; i < hosts.length; i += _batch) {
    final slice = hosts.skip(i).take(_batch).toList();
    final open = await Future.wait([for (final h in slice) probe(h, port)]);
    for (var j = 0; j < slice.length; j++) {
      if (open[j]) yield slice[j];
    }
  }
}

Stream<String> scanLan(int port) async* {
  yield* scanHosts(neighbours(await localAddresses()), port, tcpProbe);
}
