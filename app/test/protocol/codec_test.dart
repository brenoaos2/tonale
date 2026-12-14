import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/protocol/codec.dart';
import 'package:painel_pc/protocol/messages.dart';

final _dir = Directory('../protocolo/fixtures');

List<File> _fixtures() => _dir
    .listSync()
    .whereType<File>()
    .where((f) => f.path.endsWith('.json'))
    .toList()
  ..sort((a, b) => a.path.compareTo(b.path));

String _name(File f) => f.uri.pathSegments.last;

void main() {
  test('há fixtures', () => expect(_fixtures().length, greaterThan(30)));

  group('fixtures round trip', () {
    for (final f in _fixtures().where((f) => _name(f) != 'hello_v1.json')) {
      test(_name(f), () {
        final text = f.readAsStringSync();
        final msg = decode(text);
        expect(jsonDecode(encode(msg)), equals(jsonDecode(text)));
      });
    }
  });

  test('hello_v1 é versão incompatível', () {
    final text = File('../protocolo/fixtures/hello_v1.json').readAsStringSync();
    expect(() => decode(text), throwsA(isA<VersionMismatchException>()));
  });

  test('mensagem do cliente sem v é incompatível', () {
    expect(() => decode('{"t":"ping"}'),
        throwsA(isA<VersionMismatchException>()));
  });

  test('versão é checada antes dos campos desconhecidos', () {
    expect(() => decode('{"t":"ping","v":99,"novo":1}'),
        throwsA(isA<VersionMismatchException>()));
  });

  test('unknown type throws', () {
    expect(() => decode('{"t":"xyz"}'), throwsA(isA<ProtocolException>()));
    expect(() => decode('{"v":3}'), throwsA(isA<ProtocolException>()));
    expect(() => decode('nao json'), throwsA(isA<ProtocolException>()));
  });

  test('campo desconhecido é rejeitado, inclusive aninhado', () {
    expect(() => decode('{"t":"pong","x":1}'),
        throwsA(isA<ProtocolException>()));
    expect(
        () => decode('{"t":"metrics","ts":1,"cpu":{"usage":1,"perCore":[],'
            '"tempC":null,"x":1},"ram":{"usedB":1,"totalB":2},'
            '"disk":{"readBps":0,"writeBps":0},"net":{"rxBps":0,"txBps":0}}'),
        throwsA(isA<ProtocolException>()));
  });

  test('tipo de campo errado é rejeitado', () {
    expect(() => decode('{"t":"err","code":1,"msg":"x"}'),
        throwsA(isA<ProtocolException>()));
  });

  test('gpu e cpu.tempC anuláveis', () {
    final full = decode(File('../protocolo/fixtures/metrics_full.json')
        .readAsStringSync()) as MetricsMsg;
    expect(full.gpu, isNotNull);
    expect(full.cpu.tempC, 61.5);
    final none = decode(File('../protocolo/fixtures/metrics_no_gpu.json')
        .readAsStringSync()) as MetricsMsg;
    expect(none.gpu, isNull);
    expect(none.cpu.tempC, isNull);
  });

  test('catalog é distinguido pelo sentido', () {
    expect(
        decode(File('../protocolo/fixtures/catalog_req.json')
            .readAsStringSync()),
        isA<CatalogReq>());
    expect(
        decode(File('../protocolo/fixtures/catalog.json').readAsStringSync()),
        isA<CatalogMsg>());
  });

  test('encode fixa t e v', () {
    expect(jsonDecode(encode(const Ping())), {'t': 'ping', 'v': 3});
    expect(jsonDecode(encode(const Run(id: 'a', force: true))),
        {'t': 'run', 'v': 3, 'id': 'a', 'force': true});
    expect(() => encode('x'), throwsA(isA<ProtocolException>()));
  });
}
