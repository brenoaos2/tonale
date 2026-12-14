import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/features/deck/deck_validation.dart';

void main() {
  test('url validation', () {
    for (final ok in ['http://a.com', 'https://a.com/x?y=1', 'HTTPS://A.com']) {
      expect(validateUrl(ok), isNull, reason: ok);
    }
    for (final bad in [
      '',
      ' https://a.com',
      'https://a.com ',
      'ftp://a.com',
      'javascript:alert(1)',
      'file:///etc/passwd',
      'https://',
      'a.com',
      'https:///x',
    ]) {
      expect(validateUrl(bad), isNotNull, reason: bad);
    }
  });

  test('hotkey validation', () {
    for (final ok in [
      'ctrl+shift+m', 'f1', 'F24', 'alt+f4', 'ctrl+left', 'win+d', '5',
      'ctrl+alt+shift+win+a', 'ctrl+enter', 'ctrl+pagedown',
    ]) {
      expect(validateHotkey(ok), isNull, reason: ok);
    }
    for (final bad in [
      '', 'ctrl+', '+a', 'ctrl+ctrl+a', 'f25', 'f0', 'f01', 'ab', 'ctrl+shift+alt+win+x+y',
      'ctrl + a', 'ctrl+meta+a', 'ctrl+;', 'shift',
    ]) {
      expect(validateHotkey(bad), isNotNull, reason: bad);
    }
  });

  test('command and label validation', () {
    expect(validateCommand('  '), isNotNull);
    expect(validateCommand('notepad'), isNull);
    expect(validateLabel('a' * 65), isNotNull);
    expect(validateLabel('Abrir'), isNull);
  });

  test('create errors are Portuguese', () {
    expect(createErrorText('limite de ações do aparelho atingido'),
        contains('Limite de botões'));
    expect(createErrorText('parâmetros inválidos'), contains('inválido'));
    expect(createErrorText(null), contains('Não foi possível'));
  });
}
