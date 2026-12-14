import 'dart:async';
import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

const String settingsKey = 'settings.v1';
const double kMinHz = 0.5;
const double kMaxHz = 5;
const List<int> kDimMinutes = [1, 5, 10, 30];

enum OrientationMode { landscape, portrait, auto }

/// Preferências do app (o tema fica em `theme/`, os layouts em `layout/`).
class Settings {
  const Settings({
    this.hz = 1,
    this.orientation = OrientationMode.landscape,
    this.deskMode = false,
    this.dimMinutes = 5,
    this.oledProtection = true,
  });

  final double hz;
  final OrientationMode orientation;
  final bool deskMode;
  final int dimMinutes;
  final bool oledProtection;

  Settings copyWith({
    double? hz,
    OrientationMode? orientation,
    bool? deskMode,
    int? dimMinutes,
    bool? oledProtection,
  }) => Settings(
    hz: hz == null ? this.hz : clampHz(hz),
    orientation: orientation ?? this.orientation,
    deskMode: deskMode ?? this.deskMode,
    dimMinutes: dimMinutes ?? this.dimMinutes,
    oledProtection: oledProtection ?? this.oledProtection,
  );

  Map<String, dynamic> toJson() => {
    'hz': hz,
    'orientation': orientation.name,
    'deskMode': deskMode,
    'dimMinutes': dimMinutes,
    'oledProtection': oledProtection,
  };

  /// Campo ausente ou de tipo errado volta ao padrão.
  factory Settings.fromJson(Map<String, dynamic> j) {
    const d = Settings();
    final dim = j['dimMinutes'];
    return d.copyWith(
      hz: _as<num>(j['hz'])?.toDouble(),
      orientation: OrientationMode.values.asNameMap()[j['orientation']],
      deskMode: _as<bool>(j['deskMode']),
      dimMinutes: kDimMinutes.contains(dim) ? dim as int : null,
      oledProtection: _as<bool>(j['oledProtection']),
    );
  }
}

T? _as<T>(Object? v) => v is T ? v : null;

double clampHz(double hz) => hz.isNaN ? 1 : hz.clamp(kMinHz, kMaxHz);

List<DeviceOrientation> orientationsFor(OrientationMode m) => switch (m) {
  OrientationMode.landscape => const [
    DeviceOrientation.landscapeLeft,
    DeviceOrientation.landscapeRight,
  ],
  OrientationMode.portrait => const [DeviceOrientation.portraitUp],
  OrientationMode.auto => DeviceOrientation.values,
};

/// Endereço digitado: `host` ou `host:porta`; nulo se inválido.
({String host, int? port})? parseAddress(String raw) {
  final parts = raw.trim().split(':');
  if (parts.first.isEmpty || parts.length > 2) return null;
  if (parts.length == 1) return (host: parts.first, port: null);
  final port = int.tryParse(parts[1]);
  if (port == null || port < 1 || port > 65535) return null;
  return (host: parts.first, port: port);
}

Future<Settings> loadSettings() async {
  final raw = (await SharedPreferences.getInstance()).getString(settingsKey);
  if (raw == null) return const Settings();
  try {
    final json = jsonDecode(raw);
    return json is Map<String, dynamic>
        ? Settings.fromJson(json)
        : const Settings();
  } on FormatException {
    return const Settings();
  }
}

/// Valor lido no `main`, antes do primeiro quadro.
final initialSettingsProvider = Provider<Settings>((_) => const Settings());

class SettingsController extends Notifier<Settings> {
  @override
  Settings build() => ref.watch(initialSettingsProvider);

  Future<void> set(Settings next) async {
    state = next;
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(settingsKey, jsonEncode(next.toJson()));
  }
}

final settingsProvider = NotifierProvider<SettingsController, Settings>(
  SettingsController.new,
);

/// Aplica a orientação escolhida enquanto o app a observa.
final orientationSyncProvider = Provider<void>((ref) {
  final mode = ref.watch(settingsProvider.select((s) => s.orientation));
  unawaited(SystemChrome.setPreferredOrientations(orientationsFor(mode)));
});
