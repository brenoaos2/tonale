import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/theme/app_theme.dart';
import 'package:painel_pc/theme/theme_codec.dart';
import 'package:painel_pc/theme/theme_spec.dart';
import 'package:painel_pc/theme/theme_store.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('export/import round trip', () {
    for (final t in builtinThemes) {
      for (final m in ThemeModeSpec.values) {
        final spec = t.copyWith(mode: m);
        expect(importTheme(exportTheme(spec)), spec);
      }
    }
  });

  group('clipboard', () {
    String? clip;
    setUp(() {
      clip = null;
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(SystemChannels.platform, (call) async {
            if (call.method == 'Clipboard.setData') {
              clip = (call.arguments as Map)['text'] as String?;
            }
            if (call.method == 'Clipboard.getData') return {'text': clip};
            return null;
          });
    });
    tearDown(
      () => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(SystemChannels.platform, null),
    );

    test('import invalid JSON throws and keeps current', () async {
      SharedPreferences.setMockInitialValues({});
      final c = ProviderContainer();
      addTearDown(c.dispose);
      await c.read(themeControllerProvider.future);
      final ctl = c.read(themeControllerProvider.notifier);
      await ctl.set(themeRosa);
      for (final bad in [
        'nao e json',
        '[]',
        '{"name":"x"}',
        '{"name":"x","accent":"#000000","secondary":"#FFFFFF","fontFamily":"Inter","mode":"dark"}',
        '{"name":"${'a' * 3000}"}',
      ]) {
        clip = bad;
        await expectLater(
          ctl.importFromClipboard(),
          throwsA(isA<ThemeFormatException>()),
        );
        expect(c.read(themeControllerProvider).value, themeRosa);
        expect(await ThemeStore().load(), themeRosa);
      }
    });

    test(
      'valid clipboard import applies and persists; export copies',
      () async {
        SharedPreferences.setMockInitialValues({});
        final c = ProviderContainer();
        addTearDown(c.dispose);
        await c.read(themeControllerProvider.future);
        final ctl = c.read(themeControllerProvider.notifier);
        clip = exportTheme(themeAmbar);
        await ctl.importFromClipboard();
        expect(c.read(themeControllerProvider).value, themeAmbar);
        expect(await ThemeStore().load(), themeAmbar);
        clip = null;
        await ctl.exportToClipboard();
        expect(importTheme(clip!), themeAmbar);
      },
    );
  });

  test('import rejects colors that vanish on black', () {
    final json = exportTheme(themeCiano).replaceAll('#22D3EE', '#101010');
    expect(() => importTheme(json), throwsA(isA<ThemeFormatException>()));
  });

  test('import rejects unknown font', () {
    final json = exportTheme(themeCiano).replaceAll('Inter', 'Comic Sans');
    expect(() => importTheme(json), throwsA(isA<ThemeFormatException>()));
  });

  test('auto mode follows system', () {
    final auto = themeCiano.copyWith(mode: ThemeModeSpec.auto);
    expect(themeModeFor(auto.mode), ThemeMode.system);
    expect(resolveBrightness(auto, Brightness.light), Brightness.light);
    expect(resolveBrightness(auto, Brightness.dark), Brightness.dark);
    expect(resolveBrightness(themeCiano, Brightness.light), Brightness.dark);
  });

  test('builtin themes meet contrast', () {
    expect(defaultTheme.mode, ThemeModeSpec.dark);
    for (final t in builtinThemes) {
      for (final b in Brightness.values) {
        final th = buildTheme(t, b);
        final cs = th.colorScheme;
        final bg = th.scaffoldBackgroundColor;
        for (final pair in [
          [cs.onSurface, bg],
          [cs.onSurface, cs.surface],
          [cs.primary, bg],
          [cs.secondary, bg],
          [cs.onPrimary, cs.primary],
          [cs.onSecondary, cs.secondary],
        ]) {
          expect(
            contrastRatio(pair[0], pair[1]),
            greaterThanOrEqualTo(4.5),
            reason: '${t.name} $b',
          );
        }
      }
    }
    expect(
      buildTheme(themeCiano, Brightness.dark).scaffoldBackgroundColor,
      const Color(0xFF000000),
    );
  });
}
