import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/connection/lan_scan.dart';

void main() {
  test('varre a rede do celular sem incluir ele mesmo', () {
    final hosts = neighbours(['192.168.1.7']);
    expect(hosts, hasLength(253));
    expect(hosts, contains('192.168.1.42'));
    expect(hosts, isNot(contains('192.168.1.7')));
  });

  test('ignora a rede de dados móveis', () {
    expect(isLocalNetwork('wlan0'), isTrue);
    expect(isLocalNetwork('rmnet_data0'), isFalse);
    expect(isLocalNetwork('en0'), isTrue);
    expect(isLocalNetwork('pdp_ip0'), isFalse);
    expect(isLocalNetwork('utun3'), isFalse);
  });

  test('devolve só quem responde na porta', () async {
    final found = await scanHosts(
      neighbours(['10.0.0.2']),
      47821,
      (host, port) async => host == '10.0.0.200' && port == 47821,
    ).toList();
    expect(found, ['10.0.0.200']);
  });
}
