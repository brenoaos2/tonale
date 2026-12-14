import 'dart:async';

import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:painel_pc/connection/connection.dart';
import 'package:painel_pc/connection/server_store.dart';
import 'package:painel_pc/protocol/messages.dart';

/// Conexão falsa: sem rede; registra assinaturas e deixa o teste empurrar
/// métricas e estados.
class FakeConn extends ServerConnection {
  FakeConn({this.initial = ConnState.online})
      : super(store: MemoryServerStore(), deviceName: 'teste') {
    _current = initial;
  }

  final ConnState initial;
  ConnState _current = ConnState.online;
  final _stateCtl = StreamController<ConnState>.broadcast();
  final _metricsCtl = StreamController<MetricsMsg>.broadcast();
  final calls = <String>[];

  @override
  ConnState get current => _current;
  @override
  Stream<ConnState> get state => _stateCtl.stream;
  @override
  Stream<MetricsMsg> get metrics => _metricsCtl.stream;

  @override
  Future<void> start() async {}

  @override
  Future<void> subscribe(String topic, {double? hz}) async =>
      calls.add('sub:$topic');

  @override
  Future<void> unsubscribe(String topic) async => calls.add('unsub:$topic');

  void setState(ConnState s) {
    _current = s;
    _stateCtl.add(s);
  }

  void push(MetricsMsg m) => _metricsCtl.add(m);
}

MetricsMsg sampleMetrics({
  double cpu = 38,
  double? temp = 62,
  bool gpu = true,
}) =>
    MetricsMsg(
      ts: 1,
      cpu: Cpu(usage: cpu, perCore: const [10, 20, 30, 40], tempC: temp),
      ram: const Ram(usedB: 12023090176, totalB: 17179869184),
      gpu: gpu
          ? const Gpu(
              usage: 71,
              vramUsedB: 5476083302,
              vramTotalB: 8589934592,
              tempC: 74,
            )
          : null,
      disk: const Disk(readBps: 12000000, writeBps: 3000000),
      net: const Net(rxBps: 425000, txBps: 100000),
    );

List<Override> connOverrides(FakeConn conn, {bool paired = true}) => [
      serverConnectionProvider.overrideWithValue(conn),
      serverStoreProvider.overrideWithValue(_store(paired)),
    ];

ServerStore _store(bool paired) {
  final s = MemoryServerStore();
  if (paired) {
    s.save(const ServerRecord(host: 'h', port: 1, fp: 'f', cred: 'c'));
  }
  return s;
}
