import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/features/dashboard/format.dart';

void main() {
  test('alerta amarelo a partir de 80% e vermelho a partir de 92%', () {
    expect(alertFor(0.79), isNull);
    expect(alertFor(0.8), warnColor);
    expect(alertFor(0.92), badColor);
    expect(worstAlert(warnColor, badColor), badColor);
    expect(worstAlert(null, warnColor), warnColor);
  });
}
