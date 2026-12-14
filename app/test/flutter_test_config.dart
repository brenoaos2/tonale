import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';

/// Gera os certificados de teste na primeira execução (precisa do openssl).
/// Nenhuma chave fica no repositório.
Future<void> testExecutable(FutureOr<void> Function() testMain) async {
  Directory('test/fixtures').createSync(recursive: true);
  await _generateFixtures();
  await testMain();
}

/// Os arquivos de teste rodam em paralelo: um de cada vez gera os pares.
Future<void> _generateFixtures() async {
  final lock = File('test/fixtures/.lock').openSync(mode: FileMode.write);
  try {
    await lock.lock(FileLock.blockingExclusive);
    await _certificate('test/fixtures/server');
    await _certificate('test/fixtures/other');
    final pem = File('test/fixtures/server.pem').readAsStringSync();
    final der = base64.decode(
      pem.split('\n').where((l) => !l.startsWith('-----')).join().trim(),
    );
    File('test/fixtures/server.fp').writeAsStringSync('${sha256.convert(der)}\n');
  } finally {
    lock.closeSync();
  }
}

Future<void> _certificate(String base) async {
  if (File('$base.pem').existsSync()) return;
  final r = await Process.run('openssl', [
    'req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1',
    '-nodes', '-days', '3650', '-subj', '/CN=localhost',
    '-addext', 'subjectAltName=DNS:localhost,IP:127.0.0.1',
    '-keyout', '$base.key', '-out', '$base.pem',
  ]);
  if (r.exitCode != 0) throw StateError('openssl falhou: ${r.stderr}');
}
