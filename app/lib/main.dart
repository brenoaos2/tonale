import 'package:flutter/services.dart' show SystemChrome;
import 'package:flutter_localizations/flutter_localizations.dart'
    show GlobalWidgetsLocalizations;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'app_shell.dart';
import 'features/dashboard/dashboard_page.dart';
import 'features/deck/deck_page.dart';
import 'features/settings/desk_mode.dart';
import 'features/settings/pixel_shift.dart';
import 'features/settings/settings.dart';
import 'features/settings/settings_page.dart';
import 'theme/theme_store.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final settings = await loadSettings();
  // Antes do primeiro quadro, para não abrir em retrato e girar depois.
  await SystemChrome.setPreferredOrientations(
    orientationsFor(settings.orientation),
  );
  runApp(
    ProviderScope(
      overrides: [initialSettingsProvider.overrideWithValue(settings)],
      child: const PainelApp(),
    ),
  );
}

/// Abas do app; cada tarefa troca o seu placeholder pela tela real.
final List<AppTab> appTabs = [
  dashboardTab,
  deckTab,
  settingsTab,
];

class PainelApp extends ConsumerWidget {
  const PainelApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final themes = ref.watch(appThemesProvider);
    ref.watch(orientationSyncProvider);
    return MaterialApp(
      title: 'Tonale',
      debugShowCheckedModeBanner: false,
      themeMode: themes.mode,
      theme: themes.light,
      darkTheme: themes.dark,
      locale: const Locale('pt', 'BR'),
      supportedLocales: const [Locale('pt', 'BR')],
      localizationsDelegates: const [
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ],
      builder: (_, child) => DeskMode(child: PixelShift(child: child!)),
      home: AppShell(tabs: appTabs),
    );
  }
}
