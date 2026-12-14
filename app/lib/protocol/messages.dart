/// Mensagens do protocolo v1 (espelha servidor/internal/protocol).
library;

import 'json_util.dart';

const topicMetrics = 'metrics';
const topicDeck = 'deck';

/// Mensagem que sabe se serializar; `t` é fixado por cada tipo.
abstract class Message {
  const Message();
  Json toJson();
}

// ---------------------------------------------------------------- cliente

class Hello extends Message {
  const Hello({required this.device, this.token, this.cred});
  final String device;
  final String? token;
  final String? cred;

  static const keys = {'t', 'v', 'device', 'token', 'cred'};

  factory Hello.fromJson(Json j) => Hello(
        device: req<String>(j, 'device'),
        token: opt<String>(j, 'token'),
        cred: opt<String>(j, 'cred'),
      );

  @override
  Json toJson() => {
        't': 'hello',
        'v': protocolVersion,
        'device': device,
        if (token != null) 'token': token,
        if (cred != null) 'cred': cred,
      };
}

class Sub extends Message {
  const Sub({required this.topic, this.hz});
  final String topic;
  final double? hz;

  static const keys = {'t', 'v', 'topic', 'hz'};

  factory Sub.fromJson(Json j) =>
      Sub(topic: req<String>(j, 'topic'), hz: optNum(j, 'hz'));

  @override
  Json toJson() => {
        't': 'sub',
        'v': protocolVersion,
        'topic': topic,
        if (hz != null) 'hz': hz,
      };
}

class Unsub extends Message {
  const Unsub({required this.topic});
  final String topic;

  static const keys = {'t', 'v', 'topic'};

  factory Unsub.fromJson(Json j) => Unsub(topic: req<String>(j, 'topic'));

  @override
  Json toJson() => {'t': 'unsub', 'v': protocolVersion, 'topic': topic};
}

class CatalogReq extends Message {
  const CatalogReq({this.q, this.offset, this.limit});
  final String? q;
  final int? offset;
  final int? limit;

  static const keys = {'t', 'v', 'q', 'offset', 'limit'};

  factory CatalogReq.fromJson(Json j) => CatalogReq(
        q: opt<String>(j, 'q'),
        offset: opt<num>(j, 'offset')?.toInt(),
        limit: opt<num>(j, 'limit')?.toInt(),
      );

  @override
  Json toJson() => {
        't': 'catalog',
        'v': protocolVersion,
        if (q != null) 'q': q,
        if (offset != null) 'offset': offset,
        if (limit != null) 'limit': limit,
      };
}

class Create extends Message {
  const Create({required this.item, this.params});
  final String item;
  final Map<String, String>? params;

  static const keys = {'t', 'v', 'item', 'params'};

  factory Create.fromJson(Json j) => Create(
        item: req<String>(j, 'item'),
        params: _stringMap(opt<Map<dynamic, dynamic>>(j, 'params')),
      );

  static Map<String, String>? _stringMap(Map<dynamic, dynamic>? m) {
    if (m == null) return null;
    return m.map((k, v) {
      if (k is String && v is String) return MapEntry(k, v);
      throw ProtocolException('params: texto esperado');
    });
  }

  @override
  Json toJson() => {
        't': 'create',
        'v': protocolVersion,
        'item': item,
        if (params != null) 'params': params,
      };
}

/// Pede o ícone da ação [id].
class IconReq extends Message {
  const IconReq(this.id);
  final String id;

  static const keys = {'t', 'v', 'id'};

  factory IconReq.fromJson(Json j) => IconReq(req<String>(j, 'id'));

  @override
  Json toJson() => {'t': 'icon', 'v': protocolVersion, 'id': id};
}

/// Ícone da ação: PNG em base64, vazio se não há.
class IconMsg extends Message {
  const IconMsg({required this.id, required this.png});
  final String id;
  final String png;

  static const keys = {'t', 'id', 'png'};

  factory IconMsg.fromJson(Json j) =>
      IconMsg(id: req<String>(j, 'id'), png: req<String>(j, 'png'));

  @override
  Json toJson() => {'t': 'icon', 'id': id, 'png': png};
}

class Run extends Message {
  const Run({required this.id, this.arg, this.force = false});
  final String id;
  final String? arg;
  final bool force;

  static const keys = {'t', 'v', 'id', 'arg', 'force'};

  factory Run.fromJson(Json j) => Run(
        id: req<String>(j, 'id'),
        arg: opt<String>(j, 'arg'),
        force: opt<bool>(j, 'force') ?? false,
      );

  @override
  Json toJson() => {
        't': 'run',
        'v': protocolVersion,
        'id': id,
        if (arg != null) 'arg': arg,
        'force': force,
      };
}

class Ping extends Message {
  const Ping();

  static const keys = {'t', 'v'};

  @override
  Json toJson() => {'t': 'ping', 'v': protocolVersion};
}

// --------------------------------------------------------------- servidor

class Welcome extends Message {
  const Welcome({required this.host, this.cred, required this.execAllowed});
  final String host;
  final String? cred;
  final bool execAllowed;

  static const keys = {'t', 'v', 'host', 'cred', 'execAllowed'};

  factory Welcome.fromJson(Json j) => Welcome(
        host: req<String>(j, 'host'),
        cred: opt<String>(j, 'cred'),
        execAllowed: req<bool>(j, 'execAllowed'),
      );

  @override
  Json toJson() => {
        't': 'welcome',
        'v': protocolVersion,
        'host': host,
        if (cred != null) 'cred': cred,
        'execAllowed': execAllowed,
      };
}

/// Códigos de `err.code`.
class ErrCode {
  static const version = 'version';
  static const auth = 'auth';
  static const revoked = 'revoked';
  static const unavailable = 'unavailable';
  static const denied = 'denied';
  static const pending = 'pending';
}

class Err extends Message {
  const Err({required this.code, required this.msg});
  final String code;
  final String msg;

  static const keys = {'t', 'code', 'msg'};

  factory Err.fromJson(Json j) =>
      Err(code: req<String>(j, 'code'), msg: req<String>(j, 'msg'));

  @override
  Json toJson() => {'t': 'err', 'code': code, 'msg': msg};
}

class Cpu {
  const Cpu({required this.usage, required this.perCore, this.tempC});
  final double usage;
  final List<double> perCore;
  final double? tempC;

  static const keys = {'usage', 'perCore', 'tempC'};

  factory Cpu.fromJson(Object? raw) {
    final j = strictObject(raw, keys, 'cpu');
    return Cpu(
      usage: reqNum(j, 'usage'),
      perCore: reqNumList(j, 'perCore'),
      tempC: optNum(j, 'tempC'),
    );
  }

  Json toJson() => {'usage': usage, 'perCore': perCore, 'tempC': tempC};
}

class Ram {
  const Ram({required this.usedB, required this.totalB});
  final int usedB;
  final int totalB;

  factory Ram.fromJson(Object? raw) {
    final j = strictObject(raw, const {'usedB', 'totalB'}, 'ram');
    return Ram(usedB: reqInt(j, 'usedB'), totalB: reqInt(j, 'totalB'));
  }

  Json toJson() => {'usedB': usedB, 'totalB': totalB};
}

class Gpu {
  const Gpu({
    required this.usage,
    required this.vramUsedB,
    required this.vramTotalB,
    required this.tempC,
  });
  final double usage;
  final int vramUsedB;
  final int vramTotalB;
  final double tempC;

  factory Gpu.fromJson(Object? raw) {
    final j = strictObject(
        raw, const {'usage', 'vramUsedB', 'vramTotalB', 'tempC'}, 'gpu');
    return Gpu(
      usage: reqNum(j, 'usage'),
      vramUsedB: reqInt(j, 'vramUsedB'),
      vramTotalB: reqInt(j, 'vramTotalB'),
      tempC: reqNum(j, 'tempC'),
    );
  }

  Json toJson() => {
        'usage': usage,
        'vramUsedB': vramUsedB,
        'vramTotalB': vramTotalB,
        'tempC': tempC,
      };
}

class Disk {
  const Disk({required this.readBps, required this.writeBps});
  final int readBps;
  final int writeBps;

  factory Disk.fromJson(Object? raw) {
    final j = strictObject(raw, const {'readBps', 'writeBps'}, 'disk');
    return Disk(readBps: reqInt(j, 'readBps'), writeBps: reqInt(j, 'writeBps'));
  }

  Json toJson() => {'readBps': readBps, 'writeBps': writeBps};
}

class Net {
  const Net({required this.rxBps, required this.txBps});
  final int rxBps;
  final int txBps;

  factory Net.fromJson(Object? raw) {
    final j = strictObject(raw, const {'rxBps', 'txBps'}, 'net');
    return Net(rxBps: reqInt(j, 'rxBps'), txBps: reqInt(j, 'txBps'));
  }

  Json toJson() => {'rxBps': rxBps, 'txBps': txBps};
}

/// Processos de mesmo nome somados.
class ProcUse {
  const ProcUse({
    required this.name,
    required this.count,
    required this.cpu,
    required this.mem,
  });
  final String name;
  final int count;
  final double cpu;
  final int mem;

  factory ProcUse.fromJson(Object? raw) {
    final j = strictObject(raw, const {'name', 'count', 'cpu', 'mem'}, 'proc');
    return ProcUse(
      name: req<String>(j, 'name'),
      count: reqInt(j, 'count'),
      cpu: req<num>(j, 'cpu').toDouble(),
      mem: reqInt(j, 'mem'),
    );
  }

  static List<ProcUse> listFrom(Object? raw) => [
    for (final e in (raw as List?) ?? const []) ProcUse.fromJson(e),
  ];

  Json toJson() => {'name': name, 'count': count, 'cpu': cpu, 'mem': mem};
}

/// Saúde do WSL: state = running, stopped ou hung.
class Wsl {
  const Wsl({
    required this.state,
    this.memUsed = 0,
    this.memTotal = 0,
    this.swapUsed = 0,
    this.swapTotal = 0,
    this.diskFree = 0,
    this.uptimeS = 0,
    this.top = const [],
  });
  final String state;
  final int memUsed;
  final int memTotal;
  final int swapUsed;
  final int swapTotal;
  final int diskFree;
  final int uptimeS;
  final List<ProcUse> top;

  static const _keys = {
    'state',
    'memUsed',
    'memTotal',
    'swapUsed',
    'swapTotal',
    'diskFree',
    'uptimeS',
    'top',
  };

  factory Wsl.fromJson(Object? raw) {
    final j = strictObject(raw, _keys, 'wsl');
    int n(String k) => (j[k] as num?)?.toInt() ?? 0;
    return Wsl(
      state: req<String>(j, 'state'),
      memUsed: n('memUsed'),
      memTotal: n('memTotal'),
      swapUsed: n('swapUsed'),
      swapTotal: n('swapTotal'),
      diskFree: n('diskFree'),
      uptimeS: n('uptimeS'),
      top: ProcUse.listFrom(j['top']),
    );
  }

  Json toJson() => {
    'state': state,
    if (memUsed != 0) 'memUsed': memUsed,
    if (memTotal != 0) 'memTotal': memTotal,
    if (swapUsed != 0) 'swapUsed': swapUsed,
    if (swapTotal != 0) 'swapTotal': swapTotal,
    if (diskFree != 0) 'diskFree': diskFree,
    if (uptimeS != 0) 'uptimeS': uptimeS,
    if (top.isNotEmpty) 'top': [for (final p in top) p.toJson()],
  };
}

/// Fonte de energia; `watts` negativo = descarregando.
class Power {
  const Power({required this.ac, this.battery, this.watts});
  final bool ac;
  final int? battery;
  final double? watts;

  factory Power.fromJson(Object? raw) {
    final j = strictObject(raw, const {'ac', 'battery', 'watts'}, 'power');
    return Power(
      ac: req<bool>(j, 'ac'),
      battery: (j['battery'] as num?)?.toInt(),
      watts: (j['watts'] as num?)?.toDouble(),
    );
  }

  Json toJson() => {
    'ac': ac,
    if (battery != null) 'battery': battery,
    if (watts != null) 'watts': watts,
  };
}

/// Snapshot de métricas; `gpu` nulo = sem GPU NVIDIA.
class MetricsMsg extends Message {
  const MetricsMsg({
    required this.ts,
    required this.cpu,
    required this.ram,
    this.gpu,
    required this.disk,
    required this.net,
    this.top = const [],
    this.wsl,
    this.power,
  });
  final List<ProcUse> top;
  final Wsl? wsl;
  final Power? power;
  final int ts;
  final Cpu cpu;
  final Ram ram;
  final Gpu? gpu;
  final Disk disk;
  final Net net;

  static const keys = {
    't',
    'ts',
    'cpu',
    'ram',
    'gpu',
    'disk',
    'net',
    'top',
    'wsl',
    'power',
  };

  factory MetricsMsg.fromJson(Json j) => MetricsMsg(
        ts: reqInt(j, 'ts'),
        cpu: Cpu.fromJson(j['cpu']),
        ram: Ram.fromJson(j['ram']),
        gpu: j['gpu'] == null ? null : Gpu.fromJson(j['gpu']),
        disk: Disk.fromJson(j['disk']),
        net: Net.fromJson(j['net']),
        top: ProcUse.listFrom(j['top']),
        wsl: j['wsl'] == null ? null : Wsl.fromJson(j['wsl']),
        power: j['power'] == null ? null : Power.fromJson(j['power']),
      );

  @override
  Json toJson() => {
        't': 'metrics',
        'ts': ts,
        'cpu': cpu.toJson(),
        'ram': ram.toJson(),
        if (gpu != null) 'gpu': gpu!.toJson(),
        'disk': disk.toJson(),
        'net': net.toJson(),
        if (top.isNotEmpty) 'top': [for (final p in top) p.toJson()],
        if (wsl != null) 'wsl': wsl!.toJson(),
        if (power != null) 'power': power!.toJson(),
      };
}

class CatalogItem {
  const CatalogItem({
    required this.item,
    required this.label,
    required this.kind,
    required this.icon,
    required this.available,
  });
  final String item;
  final String label;
  final String kind;
  final String icon;
  final bool available;

  factory CatalogItem.fromJson(Object? raw) {
    final j = strictObject(
        raw, const {'item', 'label', 'kind', 'icon', 'available'}, 'item');
    return CatalogItem(
      item: req<String>(j, 'item'),
      label: req<String>(j, 'label'),
      kind: req<String>(j, 'kind'),
      icon: req<String>(j, 'icon'),
      available: req<bool>(j, 'available'),
    );
  }

  Json toJson() => {
        'item': item,
        'label': label,
        'kind': kind,
        'icon': icon,
        'available': available,
      };
}

class CatalogMsg extends Message {
  const CatalogMsg(
      {required this.items, required this.total, required this.offset});
  final List<CatalogItem> items;
  final int total;
  final int offset;

  static const keys = {'t', 'items', 'total', 'offset'};

  factory CatalogMsg.fromJson(Json j) => CatalogMsg(
        items: req<List<dynamic>>(j, 'items')
            .map(CatalogItem.fromJson)
            .toList(),
        total: reqInt(j, 'total'),
        offset: reqInt(j, 'offset'),
      );

  @override
  Json toJson() => {
        't': 'catalog',
        'items': items.map((e) => e.toJson()).toList(),
        'total': total,
        'offset': offset,
      };
}

/// Mensagens que só carregam `id`: created, pending, approved, rejected.
sealed class IdMsg extends Message {
  const IdMsg(this.id);
  final String id;

  static const keys = {'t', 'id'};

  String get type;

  @override
  Json toJson() => {'t': type, 'id': id};
}

class Created extends IdMsg {
  const Created(super.id);
  @override
  String get type => 'created';
}

class Pending extends IdMsg {
  const Pending(super.id);
  @override
  String get type => 'pending';
}

class Approved extends IdMsg {
  const Approved(super.id);
  @override
  String get type => 'approved';
}

class Rejected extends IdMsg {
  const Rejected(super.id);
  @override
  String get type => 'rejected';
}

/// Valores de `State.approval`.
class Approval {
  static const ok = 'ok';
  static const pending = 'pending';
  static const rejected = 'rejected';
}

class DeckState {
  const DeckState({
    required this.active,
    this.value,
    required this.approval,
    this.unavailable = false,
    this.front = false,
  });
  final bool active;
  final double? value;
  final String approval;
  final bool unavailable;

  /// App aberto e em primeiro plano no PC.
  final bool front;

  factory DeckState.fromJson(Object? raw) {
    final j = strictObject(
        raw, const {
          'active',
          'value',
          'approval',
          'unavailable',
          'front',
        }, 'state');
    return DeckState(
      active: req<bool>(j, 'active'),
      value: optNum(j, 'value'),
      approval: req<String>(j, 'approval'),
      unavailable: opt<bool>(j, 'unavailable') ?? false,
      front: opt<bool>(j, 'front') ?? false,
    );
  }

  Json toJson() => {
        'active': active,
        if (value != null) 'value': value,
        'approval': approval,
        if (unavailable) 'unavailable': true,
        if (front) 'front': true,
      };
}

class StatesMsg extends Message {
  const StatesMsg({required this.full, required this.map});
  final bool full;
  final Map<String, DeckState> map;

  static const keys = {'t', 'full', 'map'};

  factory StatesMsg.fromJson(Json j) => StatesMsg(
        full: req<bool>(j, 'full'),
        map: req<Map<dynamic, dynamic>>(j, 'map')
            .map((k, v) => MapEntry(k as String, DeckState.fromJson(v))),
      );

  @override
  Json toJson() => {
        't': 'states',
        'full': full,
        'map': map.map((k, v) => MapEntry(k, v.toJson())),
      };
}

/// Valores de `runres.code`.
class RunCode {
  static const denied = 'denied';
  static const pending = 'pending';
  static const unavailable = 'unavailable';
  static const failed = 'failed';
}

class RunRes extends Message {
  const RunRes({required this.id, required this.ok, this.code, this.msg});
  final String id;
  final bool ok;
  final String? code;
  final String? msg;

  static const keys = {'t', 'id', 'ok', 'code', 'msg'};

  factory RunRes.fromJson(Json j) => RunRes(
        id: req<String>(j, 'id'),
        ok: req<bool>(j, 'ok'),
        code: opt<String>(j, 'code'),
        msg: opt<String>(j, 'msg'),
      );

  @override
  Json toJson() => {
        't': 'runres',
        'id': id,
        'ok': ok,
        if (code != null) 'code': code,
        if (msg != null) 'msg': msg,
      };
}

class Pong extends Message {
  const Pong();

  static const keys = {'t'};

  @override
  Json toJson() => {'t': 'pong'};
}
