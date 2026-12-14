import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'app_theme.dart';
import 'theme_codec.dart';
import 'theme_spec.dart';

const String themePrefsKey = 'theme.spec.v1';

/// Persistência do tema. Valor ausente ou inválido volta ao padrão.
class ThemeStore {
  Future<ThemeSpec> load() async {
    final raw = (await SharedPreferences.getInstance()).getString(themePrefsKey);
    if (raw == null) return defaultTheme;
    try {
      return importTheme(raw);
    } on ThemeFormatException {
      return defaultTheme;
    }
  }

  Future<void> save(ThemeSpec spec) async => (await SharedPreferences.getInstance())
      .setString(themePrefsKey, exportTheme(spec));
}

class ThemeController extends AsyncNotifier<ThemeSpec> {
  @override
  Future<ThemeSpec> build() => ref.watch(themeStoreProvider).load();

  Future<void> set(ThemeSpec spec) async {
    await ref.read(themeStoreProvider).save(spec);
    state = AsyncData(spec);
  }

  /// Copia o tema atual para a área de transferência.
  Future<void> exportToClipboard() async {
    final spec = state.value ?? defaultTheme;
    await Clipboard.setData(ClipboardData(text: exportTheme(spec)));
  }

  /// Importa da área de transferência. Lança [ThemeFormatException] e mantém
  /// o tema atual se o conteúdo for inválido.
  Future<void> importFromClipboard() async {
    final data = await Clipboard.getData(Clipboard.kTextPlain);
    await set(importTheme(data?.text ?? ''));
  }
}

final themeStoreProvider = Provider<ThemeStore>((_) => ThemeStore());

final themeControllerProvider =
    AsyncNotifierProvider<ThemeController, ThemeSpec>(ThemeController.new);

/// Temas prontos para o `MaterialApp`.
class AppThemes {
  const AppThemes(this.light, this.dark, this.mode);
  final ThemeData light;
  final ThemeData dark;
  final ThemeMode mode;
}

AppThemes buildAppThemes(ThemeSpec spec) => AppThemes(
      buildTheme(spec, Brightness.light),
      buildTheme(spec, Brightness.dark),
      themeModeFor(spec.mode),
    );

final appThemesProvider = Provider<AppThemes>((ref) {
  final spec = ref.watch(themeControllerProvider).value ?? defaultTheme;
  return buildAppThemes(spec);
});
