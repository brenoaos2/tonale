import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nsd/nsd.dart' as nsd;
import 'package:painel_pc/connection/discovery.dart';

void main() {
  late List<String> calls;
  late Completer<nsd.Discovery> startGate;

  DiscoveryBackend backend({bool failStart = false}) => DiscoveryBackend(
        acquire: () async => calls.add('acquire'),
        release: () async => calls.add('release'),
        start: () {
          calls.add('start');
          if (failStart) return Future.error(StateError('boom'));
          return startGate.future;
        },
        stop: (d) async => calls.add('stop'),
      );

  setUp(() {
    calls = [];
    startGate = Completer<nsd.Discovery>();
  });

  test('cancel before startDiscovery finishes stops discovery and releases lock',
      () async {
    final sub = discover(backend: backend()).listen((_) {});
    await Future<void>.delayed(Duration.zero);
    await sub.cancel();
    startGate.complete(nsd.Discovery('d1'));
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(calls, containsAllInOrder(['acquire', 'start', 'release', 'stop']));
    expect(calls.where((c) => c == 'release').length, 1);
  });

  test('startDiscovery error releases lock and surfaces error', () async {
    final errors = <Object>[];
    final sub = discover(backend: backend(failStart: true))
        .listen((_) {}, onError: errors.add);
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(errors, hasLength(1));
    expect(calls, ['acquire', 'start', 'release']);
    await sub.cancel();
  });
}
