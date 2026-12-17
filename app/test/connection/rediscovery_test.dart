import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/connection/connection.dart';
import 'package:painel_pc/connection/rediscovery.dart';
import 'package:painel_pc/connection/server_store.dart';

import 'fake_server.dart';

void main() {
  test('IP do PC mudou e o mDNS não ajudou: a varredura reencontra', () async {
    final server = await FakeServer.start();
    final store = MemoryServerStore();
    final fp = File('test/fixtures/server.fp').readAsStringSync().trim();
    // Endereço antigo, onde ninguém mais responde.
    await store.save(
      ServerRecord(host: '127.0.0.9', port: server.port, fp: fp, cred: 'c'),
    );
    final conn = ServerConnection(
      store: store,
      deviceName: 'teste',
      delay: (_) => const Duration(milliseconds: 50),
    );
    final container = ProviderContainer(
      overrides: [
        serverConnectionProvider.overrideWithValue(conn),
        discoveryProvider.overrideWithValue(() => const Stream.empty()),
        lanScanProvider.overrideWithValue((_) => Stream.value('127.0.0.1')),
      ],
    );
    addTearDown(() async {
      container.dispose();
      await conn.dispose();
      await server.close();
    });
    container.listen(rediscoveryProvider, (_, _) {});
    await conn.start();
    for (var i = 0; i < 300 && conn.current != ConnState.online; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 50));
    }
    expect(conn.current, ConnState.online);
    expect((await store.load())!.host, '127.0.0.1');
    expect((await store.load())!.cred, 'c');
  }, timeout: const Timeout(Duration(seconds: 30)));
}
