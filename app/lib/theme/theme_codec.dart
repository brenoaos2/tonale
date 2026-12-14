import 'dart:convert';

import 'package:flutter/painting.dart';

import 'app_theme.dart';
import 'theme_spec.dart';

/// Tamanho máximo aceito do JSON de tema importado.
const int maxThemeJsonChars = 2048;
const int _maxNameChars = 40;

/// Contraste mínimo de uma cor importada contra o fundo preto.
const double minImportContrast = 3.0;
final RegExp _hexColor = RegExp(r'^#[0-9a-fA-F]{6}$');

class ThemeFormatException implements Exception {
  const ThemeFormatException(this.message);
  final String message;

  @override
  String toString() => 'ThemeFormatException: $message';
}

String _hex(Color c) {
  final rgb = c.toARGB32() & 0xFFFFFF;
  return '#${rgb.toRadixString(16).padLeft(6, '0').toUpperCase()}';
}

String exportTheme(ThemeSpec t) => jsonEncode({
  'name': t.name,
  'accent': _hex(t.accent),
  'secondary': _hex(t.secondary),
  'fontFamily': t.fontFamily,
  'mode': t.mode.name,
});

/// Lê um tema; qualquer problema lança [ThemeFormatException] sem efeitos.
ThemeSpec importTheme(String json) {
  final map = _decodeObject(json);
  final name = _string(map, 'name');
  if (name.isEmpty || name.length > _maxNameChars) {
    throw const ThemeFormatException('nome inválido');
  }
  final font = _string(map, 'fontFamily');
  if (!bundledFonts.contains(font)) {
    throw ThemeFormatException('fonte não empacotada: $font');
  }
  return ThemeSpec(
    name: name,
    accent: _visibleColor(map, 'accent'),
    secondary: _visibleColor(map, 'secondary'),
    fontFamily: font,
    mode: _mode(_string(map, 'mode')),
  );
}

Map<String, dynamic> _decodeObject(String json) {
  if (json.length > maxThemeJsonChars) {
    throw const ThemeFormatException('JSON grande demais');
  }
  Object? decoded;
  try {
    decoded = jsonDecode(json);
  } on FormatException {
    throw const ThemeFormatException('JSON inválido');
  }
  if (decoded is! Map<String, dynamic>) {
    throw const ThemeFormatException('esperado um objeto JSON');
  }
  return decoded;
}

String _string(Map<String, dynamic> m, String key) {
  final v = m[key];
  if (v is! String) throw ThemeFormatException('campo ausente: $key');
  return v;
}

Color _color(Map<String, dynamic> m, String key) {
  final s = _string(m, key);
  if (!_hexColor.hasMatch(s)) throw ThemeFormatException('cor inválida: $key');
  return Color(0xFF000000 | int.parse(s.substring(1), radix: 16));
}

/// Cor que não some no fundo OLED preto (no claro, o tema a escurece).
Color _visibleColor(Map<String, dynamic> m, String key) {
  final c = _color(m, key);
  if (contrastRatio(c, oledBackground) < minImportContrast) {
    throw ThemeFormatException('cor "$key" escura demais: some no fundo preto');
  }
  return c;
}

ThemeModeSpec _mode(String s) {
  for (final m in ThemeModeSpec.values) {
    if (m.name == s) return m;
  }
  throw ThemeFormatException('modo inválido: $s');
}
