import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/connection/backoff.dart';
import 'package:painel_pc/connection/pinned_socket.dart';

import 'fake_server.dart';

void main() {
  final fp = File('test/fixtures/server.fp').readAsStringSync().trim();

  test('fingerprint matches openssl', () {
    final der = _derOf('test/fixtures/server.pem');
    expect(fingerprintOf(der), fp);
  });

  test('accepts pinned certificate', () async {
    final server = await FakeServer.start();
    addTearDown(server.close);
    final ws = await connectPinned('127.0.0.1', server.port, fp);
    expect(ws.readyState, WebSocket.open);
    await ws.close();
  });

  test('rejects certificate with other fingerprint', () async {
    final server = await FakeServer.start(cert: 'other');
    addTearDown(server.close);
    await expectLater(
      connectPinned('127.0.0.1', server.port, fp),
      throwsA(isA<CertificateMismatch>()),
    );
    expect(server.connections, 0);
  });

  test('nextDelay grows and caps', () {
    final d = [for (var i = 0; i < 10; i++) nextDelay(i)];
    for (var i = 1; i < d.length; i++) {
      expect(d[i] >= d[i - 1], isTrue);
    }
    expect(d.first, const Duration(seconds: 1));
    expect(nextDelay(5), maxBackoff);
    expect(nextDelay(1000), maxBackoff);
  });
}

List<int> _derOf(String path) {
  final pem = File(path).readAsStringSync();
  final b64 = pem
      .split('\n')
      .where((l) => l.isNotEmpty && !l.startsWith('-----'))
      .join();
  return base64Decode(b64);
}
