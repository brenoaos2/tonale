/// Ponta a ponta contra o servidor Go real (`scripts/e2e.sh`). Sem a variável
/// `PAINELPC_E2E_SERVER` o teste é pulado.
library;

import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/connection/connection.dart';
import 'package:painel_pc/connection/server_store.dart';
import 'package:painel_pc/protocol/messages.dart';

void main() {
  final binary = Platform.environment['PAINELPC_E2E_SERVER'];

  test(
    'pair, metrics, run, approval and revocation',
    () async {
      final server = await Process.start(binary!, const []);
      addTearDown(server.kill);
      final lines = server.stdout
          .transform(utf8.decoder)
          .transform(const LineSplitter())
          .asBroadcastStream();
      unawaited(server.stderr.transform(utf8.decoder).forEach(printOnFailure));
      final qr = (await lines.first).substring('qr '.length);

      final store = MemoryServerStore();
      final conn = ServerConnection(store: store, deviceName: 'e2e');
      addTearDown(conn.dispose);
      final states = <String, DeckState>{};
      conn.states.listen((m) => states.addAll(m.map));

      final metrics = conn.metrics.first;
      await conn.subscribe(topicMetrics, hz: 5);
      final record = await conn.pairFromQr(qr);
      expect((record.name, record.cred != null), ('pc-e2e', true));
      expect((await metrics).cpu.usage, 42);

      await conn.subscribe(topicDeck);
      final found = await conn.catalog();
      expect(found.items.map((i) => i.item), contains('media:next'));
      // Busca sem acento acha item acentuado ("Próxima faixa").
      final plain = await conn.catalog(q: 'proxima');
      expect(plain.items.map((i) => i.item), contains('media:next'));
      // É por este rótulo que o seletor descobre se o comando livre está ligado.
      Future<Iterable<String>> free() async =>
          (await conn.catalog(q: 'Comando livre')).items.map((i) => i.item);
      expect(await free(), isNot(contains('exec')));
      server.stdin.writeln('allowfree');
      // O pedido seguinte pode chegar antes de o servidor ler a linha.
      final end = DateTime.now().add(const Duration(seconds: 5));
      while (!(await free()).contains('exec')) {
        if (DateTime.now().isAfter(end)) fail('comando livre não apareceu');
        await Future<void>.delayed(const Duration(milliseconds: 20));
      }

      final next = await conn.create('media:next');
      expect(next.pending, isFalse);
      expect(await conn.icon(next.id), isNull); // mídia não tem ícone
      final sent = lines.firstWhere((l) => l.startsWith('media '));
      expect((await conn.run(next.id)).ok, isTrue);
      await sent.timeout(const Duration(seconds: 5));

      final url = await conn.create('url', {'url': 'https://example.com'});
      expect(url.pending, isTrue);
      expect((await conn.run(url.id)).code, RunCode.pending);
      server.stdin.writeln('approve');
      await _until(() => states[url.id]?.approval == Approval.ok);

      server.stdin.writeln('revoke');
      await _until(() => conn.current == ConnState.revoked);
      expect(await store.load(), isNull);

      // Fim da entrada: o servidor encerra e apaga o diretório temporário.
      await server.stdin.close();
      expect(await server.exitCode.timeout(const Duration(seconds: 10)), 0);
    },
    skip: binary == null ? 'rode scripts/e2e.sh' : false,
    timeout: const Timeout(Duration(seconds: 60)),
  );
}

Future<void> _until(bool Function() done) async {
  final end = DateTime.now().add(const Duration(seconds: 10));
  while (!done()) {
    if (DateTime.now().isAfter(end)) fail('condição não atendida');
    await Future<void>.delayed(const Duration(milliseconds: 20));
  }
}
