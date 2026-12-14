import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../app_shell.dart';
import '../../connection/connection.dart';
import '../../connection/pinned_socket.dart';
import '../../connection/server_store.dart';

const _channel = MethodChannel('com.painelpc.app/update');
const _kMac = 'wake.mac';
const _kBroadcast = 'wake.broadcast';
const Duration _timeout = Duration(seconds: 15);

/// O que o PC informa em `/app/info`.
class ServerInfo {
  const ServerInfo({this.build = 0, this.sha256 = '', this.mac, this.broadcast});

  factory ServerInfo.fromJson(Map<String, dynamic> j) => ServerInfo(
    build: j['build'] as int? ?? 0,
    sha256: j['sha256'] as String? ?? '',
    mac: j['mac'] as String?,
    broadcast: j['broadcast'] as String?,
  );

  final int build;
  final String sha256;
  final String? mac;
  final String? broadcast;
}

/// Pacote mágico do Wake-on-LAN: 6 bytes 0xFF e o MAC 16 vezes. Nulo se o
/// MAC for inválido.
Uint8List? magicPacket(String mac) {
  final parts = mac.split(RegExp('[:-]'));
  if (parts.length != 6) return null;
  final bytes = [for (final p in parts) int.tryParse(p, radix: 16)];
  if (bytes.any((b) => b == null || b > 255)) return null;
  return Uint8List.fromList([
    ...List.filled(6, 0xFF),
    for (var i = 0; i < 16; i++) ...bytes.cast<int>(),
  ]);
}

/// Versão nova disponível no PC e dados para ligá-lo.
class UpdateState {
  const UpdateState({this.offer, this.mac, this.busy = false, this.error});
  final ServerInfo? offer;
  final String? mac;
  final bool busy;
  final String? error;

  UpdateState copy({ServerInfo? offer, String? mac, bool? busy, String? error}) =>
      UpdateState(
        offer: offer ?? this.offer,
        mac: mac ?? this.mac,
        busy: busy ?? this.busy,
        error: error,
      );
}

class AppUpdate extends Notifier<UpdateState> {
  @override
  UpdateState build() {
    unawaited(_loadWake());
    // Versão incompatível também dispara: é quando mais precisa atualizar.
    ref.listen(connStatusProvider, (_, s) {
      if (s == ConnState.online || s == ConnState.versionMismatch) {
        unawaited(check());
      }
    }, fireImmediately: true);
    return const UpdateState();
  }

  Future<void> _loadWake() async {
    final p = await SharedPreferences.getInstance();
    final mac = p.getString(_kMac);
    if (mac != null) state = state.copy(mac: mac);
  }

  Future<T> _get<T>(
    String path,
    Future<T> Function(HttpClientResponse r) read,
  ) async {
    final ServerRecord? rec = await ref.read(serverStoreProvider).load();
    final cred = rec?.cred;
    if (rec == null || cred == null) throw const SocketException('sem par');
    final client = pinnedClient(rec.fp)..connectionTimeout = _timeout;
    try {
      final url = Uri(scheme: 'https', host: rec.host, port: rec.port, path: path);
      final req = await client.getUrl(url).timeout(_timeout);
      req.headers.set(HttpHeaders.authorizationHeader, 'Bearer $cred');
      final res = await req.close().timeout(_timeout);
      if (res.statusCode != 200) throw HttpException('HTTP ${res.statusCode}');
      return await read(res);
    } finally {
      client.close(force: true);
    }
  }

  /// Pergunta ao PC se há versão mais nova. Falha de rede é ignorada.
  Future<void> check() async {
    try {
      final info = await _get(
        '/app/info',
        (r) async => ServerInfo.fromJson(
          jsonDecode(await utf8.decodeStream(r)) as Map<String, dynamic>,
        ),
      );
      await _saveWake(info);
      final mine = await _channel.invokeMethod<int>('build') ?? 0;
      if (info.build > mine) state = state.copy(offer: info);
    } on Object {
      // Servidor antigo, sem rede ou sem o canal nativo: tenta na próxima.
    }
  }

  Future<void> _saveWake(ServerInfo info) async {
    final mac = info.mac;
    if (mac == null || magicPacket(mac) == null) return;
    final p = await SharedPreferences.getInstance();
    await p.setString(_kMac, mac);
    await p.setString(_kBroadcast, info.broadcast ?? '');
    state = state.copy(offer: state.offer, mac: mac);
  }

  /// Baixa, confere o resumo e entrega ao instalador do sistema.
  Future<void> install() async {
    final offer = state.offer;
    if (offer == null || state.busy) return;
    state = state.copy(busy: true);
    try {
      final dir = await _channel.invokeMethod<String>('dir');
      final file = File('$dir/painel-pc.apk');
      await _get('/app/apk', (r) => r.pipe(file.openWrite()));
      final sum = (await sha256.bind(file.openRead()).first).toString();
      if (sum != offer.sha256) throw const FormatException('arquivo corrompido');
      await _channel.invokeMethod<void>('install', file.path);
      state = state.copy(busy: false);
    } on Object {
      state = state.copy(busy: false, error: 'Não consegui atualizar.');
    }
  }

  /// Envia o pacote que liga o PC (precisa de Wake-on-LAN ativo nele).
  Future<void> wake() async {
    final p = await SharedPreferences.getInstance();
    final packet = magicPacket(p.getString(_kMac) ?? '');
    if (packet == null) return;
    final socket = await RawDatagramSocket.bind(InternetAddress.anyIPv4, 0);
    try {
      socket.broadcastEnabled = true;
      for (final to in {p.getString(_kBroadcast), '255.255.255.255'}) {
        final ip = InternetAddress.tryParse(to ?? '');
        if (ip != null) socket.send(packet, ip, 9);
      }
    } finally {
      socket.close();
    }
  }
}

final appUpdateProvider = NotifierProvider<AppUpdate, UpdateState>(
  AppUpdate.new,
);
