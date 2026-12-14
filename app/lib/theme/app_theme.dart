import 'package:flutter/scheduler.dart' show SchedulerBinding;
import 'package:material_ui/material_ui.dart';

import 'theme_spec.dart';

/// Paleta OLED: fundo preto, superfícies quase pretas.
const Color oledBackground = Color(0xFF000000);
const Color oledSurface = Color(0xFF0B0B0D);
const Color oledText = Color(0xFFEDEDF0);
const Color lightBackground = Color(0xFFFFFFFF);
const Color lightSurface = Color(0xFFF2F3F5);
const Color lightText = Color(0xFF111114);

Color backgroundOf(Brightness b) =>
    b == Brightness.dark ? oledBackground : lightBackground;
Color textOf(Brightness b) => b == Brightness.dark ? oledText : lightText;

/// Razão de contraste WCAG entre duas cores.
double contrastRatio(Color a, Color b) {
  final la = a.computeLuminance();
  final lb = b.computeLuminance();
  final hi = la > lb ? la : lb;
  final lo = la > lb ? lb : la;
  return (hi + 0.05) / (lo + 0.05);
}

ThemeMode themeModeFor(ThemeModeSpec m) => switch (m) {
  ThemeModeSpec.dark => ThemeMode.dark,
  ThemeModeSpec.light => ThemeMode.light,
  ThemeModeSpec.auto => ThemeMode.system,
};

/// Brilho efetivo; no modo auto segue [system].
Brightness resolveBrightness(ThemeSpec spec, Brightness system) =>
    switch (spec.mode) {
      ThemeModeSpec.dark => Brightness.dark,
      ThemeModeSpec.light => Brightness.light,
      ThemeModeSpec.auto => system,
    };

Brightness currentSystemBrightness() =>
    SchedulerBinding.instance.platformDispatcher.platformBrightness;

/// Contraste mínimo de texto/ícone.
const double minContrast = 4.5;

/// Cor de destaque legível sobre o fundo de [b]: no claro escurece até
/// atingir [minContrast] sobre branco.
Color accentOn(Color c, Brightness b) {
  if (b == Brightness.dark) return c;
  var hsl = HSLColor.fromColor(c);
  while (contrastRatio(hsl.toColor(), lightBackground) < minContrast &&
      hsl.lightness > 0) {
    hsl = hsl.withLightness((hsl.lightness - 0.02).clamp(0.0, 1.0));
  }
  return hsl.toColor();
}

/// Texto escuro ou claro, o que contrastar mais com [c].
Color onColor(Color c) =>
    contrastRatio(oledBackground, c) >= contrastRatio(lightBackground, c)
    ? oledBackground
    : lightBackground;

ThemeData buildTheme(ThemeSpec spec, Brightness brightness) {
  final dark = brightness == Brightness.dark;
  final bg = backgroundOf(brightness);
  final surface = dark ? oledSurface : lightSurface;
  final primary = accentOn(spec.accent, brightness);
  final secondary = accentOn(spec.secondary, brightness);
  final scheme = ColorScheme(
    brightness: brightness,
    primary: primary,
    onPrimary: onColor(primary),
    secondary: secondary,
    onSecondary: onColor(secondary),
    error: const Color(0xFFFF6B6B),
    onError: oledBackground,
    surface: surface,
    onSurface: textOf(brightness),
  );
  return ThemeData(
    useMaterial3: true,
    fontFamily: spec.fontFamily,
    colorScheme: scheme,
    scaffoldBackgroundColor: bg,
    canvasColor: bg,
    cardColor: surface,
  );
}
