import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/connection/pairing.dart';

final _fp = 'a' * 64;

void main() {
  test('parseQrPayload valid', () {
    final p = parseQrPayload(
        'painelpc://pair?host=192.168.0.10&port=8443&tok=abc&fp=${_fp.toUpperCase()}');
    expect(p.host, '192.168.0.10');
    expect(p.port, 8443);
    expect(p.token, 'abc');
    expect(p.fp, _fp);
  });

  test('parseQrPayload invalid', () {
    final bad = [
      'http://pair?host=h&port=1&tok=t&fp=$_fp',
      'painelpc://other?host=h&port=1&tok=t&fp=$_fp',
      'painelpc://pair?port=1&tok=t&fp=$_fp',
      'painelpc://pair?host=h&port=0&tok=t&fp=$_fp',
      'painelpc://pair?host=h&port=65536&tok=t&fp=$_fp',
      'painelpc://pair?host=h&port=x&tok=t&fp=$_fp',
      'painelpc://pair?host=h&port=1&tok=&fp=$_fp',
      'painelpc://pair?host=h&port=1&tok=t&fp=${'a' * 63}',
      'painelpc://pair?host=h&port=1&tok=t&fp=${'g' * 64}',
      '',
    ];
    for (final s in bad) {
      expect(() => parseQrPayload(s), throwsA(isA<QrFormatException>()), reason: s);
    }
  });
}
