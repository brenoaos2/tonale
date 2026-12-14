import 'package:flutter/painting.dart';

enum ThemeModeSpec { dark, light, auto }

/// Fontes empacotadas em `assets/fonts` (as únicas aceitas na importação).
const List<String> bundledFonts = ['Inter'];

/// Especificação de tema: duas cores de destaque, fonte e modo.
class ThemeSpec {
  const ThemeSpec({
    required this.name,
    required this.accent,
    required this.secondary,
    this.fontFamily = 'Inter',
    this.mode = ThemeModeSpec.dark,
  });

  final String name;
  final Color accent;
  final Color secondary;
  final String fontFamily;
  final ThemeModeSpec mode;

  ThemeSpec copyWith({ThemeModeSpec? mode}) => ThemeSpec(
        name: name,
        accent: accent,
        secondary: secondary,
        fontFamily: fontFamily,
        mode: mode ?? this.mode,
      );

  @override
  bool operator ==(Object other) =>
      other is ThemeSpec &&
      other.name == name &&
      other.accent == accent &&
      other.secondary == secondary &&
      other.fontFamily == fontFamily &&
      other.mode == mode;

  @override
  int get hashCode => Object.hash(name, accent, secondary, fontFamily, mode);
}

const ThemeSpec themeCiano = ThemeSpec(
    name: 'Ciano', accent: Color(0xFF22D3EE), secondary: Color(0xFF0EA5E9));
const ThemeSpec themeRosa = ThemeSpec(
    name: 'Rosa', accent: Color(0xFFF472B6), secondary: Color(0xFFC084FC));
const ThemeSpec themeVerde = ThemeSpec(
    name: 'Verde', accent: Color(0xFF4ADE80), secondary: Color(0xFF2DD4BF));
const ThemeSpec themeAmbar = ThemeSpec(
    name: 'Âmbar', accent: Color(0xFFFBBF24), secondary: Color(0xFFFB923C));

const List<ThemeSpec> builtinThemes = [
  themeCiano,
  themeRosa,
  themeVerde,
  themeAmbar,
];

/// Tema padrão: ciano, escuro.
const ThemeSpec defaultTheme = themeCiano;
