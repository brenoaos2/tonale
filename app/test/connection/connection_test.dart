import 'dart:async';
import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/connection/connection.dart';
import 'package:painel_pc/connection/server_store.dart';

import 'fake_server.dart';

void main() {
  group('late', lateTests);
  final fp = File('test/fixtures/server.fp').readAsStringSync().trim();
  late FakeServer server;
  late MemoryServerStore store;
  late ServerConnection conn;

  setUp(() async {
    server = await FakeServer.start();
    store = MemoryServerStore();
    await store.save(ServerRecord(host: '127.0.0.1', port: server.port, fp: fp, cred: 'cred-1'));
    conn = ServerConnection(
      store: store,
      deviceName: 'teste',
      delay: (_) => const Duration(milliseconds: 50),
    );
  });
  tearDown(() async {
    await conn.dispose();
    await server.close();
  });

  Future<void> online() async {
    await conn.start();
    await until(() => conn.current == ConnState.online);
  }

  test('connects with cred and goes online', () async {
    await online();
    expect(server.ofType('hello').single['cred'], 'cred-1');
  });

  test('envia ping parado e reconecta se o computador emudece', () async {
    await conn.dispose();
    conn = ServerConnection(
      store: store,
      deviceName: 'teste',
      delay: (_) => const Duration(milliseconds: 50),
      heartbeat: const Duration(milliseconds: 40),
    );
    await online();
    await Future<void>.delayed(const Duration(milliseconds: 400));
    expect(server.ofType('ping').length, greaterThan(3));
    expect(server.connections, 1);
    server.answerPing = false;
    await until(() => server.connections > 1);
  });

  test('app lifecycle paused unsubscribes metrics and deck', () async {
    await online();
    await conn.subscribe('metrics', hz: 1);
    await conn.subscribe('deck');
    await until(() => server.ofType('sub').length == 2);
    conn.onLifecycle(AppLifecycleState.paused);
    await until(() => server.ofType('unsub').length == 2);
    expect(server.ofType('unsub').map((m) => m['topic']).toSet(), {'metrics', 'deck'});
    await until(() => server.sockets.every((s) => s.closeCode != null));
    expect(conn.current, ConnState.offline);
  });

  test('resumed resubscribes', () async {
    await online();
    await conn.subscribe('metrics', hz: 2);
    await until(() => server.ofType('sub').length == 1);
    conn.onLifecycle(AppLifecycleState.paused);
    await until(() => conn.current == ConnState.offline);
    conn.onLifecycle(AppLifecycleState.resumed);
    await until(() => server.ofType('sub').length == 2);
    expect(server.ofType('sub').last, containsPair('topic', 'metrics'));
    expect(server.ofType('sub').last['hz'], 2);
    expect(conn.current, ConnState.online);
  });

  test('revoked error returns to pairing state', () async {
    await online();
    server.sendAll({'t': 'err', 'code': 'revoked', 'msg': 'x'});
    await until(() => conn.current == ConnState.revoked);
    expect(conn.current.needsPairing, isTrue);
    expect(conn.current.message, contains('Pareie novamente'));
    expect(await store.load(), isNull);
  });

  test('cert changed shows repair message', () async {
    await server.close();
    server = await FakeServer.start(cert: 'other');
    await store.save(ServerRecord(host: '127.0.0.1', port: server.port, fp: fp, cred: 'cred-1'));
    await conn.start();
    await until(() => conn.current == ConnState.certChanged);
    expect(conn.current.needsPairing, isTrue);
    expect(conn.current.message, contains('certificado'));
    expect(server.connections, 0);
  });

  test('version err shows incompatible', () async {
    await online();
    server.sendAll({'t': 'err', 'code': 'version', 'msg': 'x'});
    await until(() => conn.current == ConnState.versionMismatch);
    expect(conn.current.message, contains('incompatível'));
  });

  test('reconnects after server drops connection', () async {
    await online();
    await server.sockets.first.close();
    await until(() => server.connections == 2 && conn.current == ConnState.online);
  });

  test('catalog, run and metrics round trip', () async {
    await online();
    server.messages.listen((m) {
      if (m['t'] == 'catalog') {
        server.sendAll({'t': 'catalog', 'items': [], 'total': 0, 'offset': 0});
      } else if (m['t'] == 'run') {
        server.sendAll({'t': 'runres', 'id': m['id'], 'ok': true});
      }
    });
    expect((await conn.catalog(q: 'a')).total, 0);
    expect((await conn.run('x')).ok, isTrue);
  });

  test('create resolves created, pending and rejected replies', () async {
    await online();
    Future<CreateReply> ask(Map<String, dynamic> reply) {
      final f = conn.create('url', {'url': 'https://x'});
      server.sendAll(reply);
      return f;
    }

    final ok = await ask({'t': 'created', 'id': 'a1'});
    expect((ok.id, ok.pending), ('a1', false));
    final wait = await ask({'t': 'pending', 'id': 'a2'});
    expect((wait.id, wait.pending), ('a2', true));
    await expectLater(
      ask({'t': 'err', 'code': 'denied', 'msg': 'limite de ações'}),
      throwsA(isA<CreateRejected>()),
    );
    expect(conn.current, ConnState.online);
  });

  test('icon reply is matched by id', () async {
    await online();
    final a = conn.icon('a');
    final b = conn.icon('b');
    server.sendAll({'t': 'icon', 'id': 'b', 'png': ''});
    server.sendAll({'t': 'icon', 'id': 'a', 'png': 'cG5n'});
    expect(await a, 'png'.codeUnits);
    expect(await b, isNull);
  });

  test('pairFromQr stores cred, host, port and fp', () async {
    await store.clear();
    final qr = 'painelpc://pair?host=127.0.0.1&port=${server.port}&tok=tk&fp=$fp';
    final rec = await conn.pairFromQr(qr);
    expect(rec.cred, 'cred-1');
    expect((await store.load())!.fp, fp);
    expect(server.ofType('hello').first['token'], 'tk');
    await until(() => conn.current == ConnState.online);
  });

  test('pairFromQr with wrong fingerprint fails and stores nothing', () async {
    await store.clear();
    final qr = 'painelpc://pair?host=127.0.0.1&port=${server.port}&tok=tk&fp=${'0' * 64}';
    await expectLater(conn.pairFromQr(qr), throwsA(isA<PairingFailure>()));
    expect(await store.load(), isNull);
  });

  test('manual address never pairs for the first time', () async {
    await store.clear();
    expect(await conn.useAddress('127.0.0.1', port: server.port), isFalse);
    expect(server.connections, 0);
  });

  test('manual address re-finds an already paired server', () async {
    expect(await conn.useAddress('127.0.0.1', port: server.port), isTrue);
    expect((await store.load())!.fp, fp);
  });
}

void lateTests() {
  final fp = File('test/fixtures/server.fp').readAsStringSync().trim();
  late FakeServer server;
  late MemoryServerStore store;
  late ServerConnection conn;

  setUp(() async {
    server = await FakeServer.start();
    store = MemoryServerStore();
    await store.save(ServerRecord(host: '127.0.0.1', port: server.port, fp: fp, cred: 'cred-1'));
    conn = ServerConnection(
      store: store,
      deviceName: 'teste',
      delay: (_) => const Duration(milliseconds: 50),
      requestTimeout: const Duration(milliseconds: 800),
    );
  });
  tearDown(() async {
    await conn.dispose();
    await server.close();
  });

  Future<void> online() async {
    await conn.start();
    await until(() => conn.current == ConnState.online);
  }

  test('late response after timeout does not shift later requests', () async {
    await online();
    await expectLater(conn.catalog(q: 'a'), throwsA(isA<TimeoutException>()));
    server.sendAll({'t': 'catalog', 'items': [], 'total': 99, 'offset': 0}); // tardia
    await Future<void>.delayed(const Duration(milliseconds: 50));
    final second = conn.catalog(q: 'b');
    server.sendAll({'t': 'catalog', 'items': [], 'total': 7, 'offset': 0});
    expect((await second).total, 7);
  });

  test('late create reply does not answer the next create', () async {
    await online();
    await expectLater(conn.create('a'), throwsA(isA<TimeoutException>()));
    final second = conn.create('b');
    await until(() => server.ofType('create').length == 2);
    server.sendAll({'t': 'created', 'id': 'velho'});
    server.sendAll({'t': 'created', 'id': 'novo'});
    expect((await second).id, 'novo');
  });

  test('two simultaneous runs of the same id both complete', () async {
    await online();
    final a = conn.run('x');
    final b = conn.run('x');
    await until(() => server.ofType('run').length == 2);
    server.sendAll({'t': 'runres', 'id': 'x', 'ok': true});
    server.sendAll({'t': 'runres', 'id': 'x', 'ok': false, 'code': 'failed'});
    expect((await a).ok, isTrue);
    expect((await b).ok, isFalse);
  });

  test('start while online closes the previous socket', () async {
    await online();
    await conn.start();
    await until(() => server.connections == 2);
    await until(() => server.sockets.first.closeCode != null);
    expect(conn.current, ConnState.online);
  });

  test('pause during store load does not connect', () async {
    final slow = _SlowStore(store);
    final c = ServerConnection(store: slow, deviceName: 't');
    final f = c.start();
    c.pause();
    slow.gate.complete();
    await f;
    await Future<void>.delayed(const Duration(milliseconds: 100));
    expect(server.connections, 0);
    await c.dispose();
  });
}

class _SlowStore implements ServerStore {
  _SlowStore(this.inner);
  final ServerStore inner;
  final gate = Completer<void>();
  @override
  Future<ServerRecord?> load() async {
    await gate.future;
    return inner.load();
  }

  @override
  Future<void> save(ServerRecord r) => inner.save(r);
  @override
  Future<void> clear() => inner.clear();
}
