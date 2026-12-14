import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/features/update/app_update.dart';

void main() {
  test('magic packet repeats the MAC 16 times', () {
    final p = magicPacket('aa:bb:cc:dd:ee:0f')!;
    expect(p.length, 102);
    expect(p.sublist(0, 6), List.filled(6, 255));
    expect(p.sublist(96), [0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x0f]);
    expect(magicPacket('aa:bb'), isNull);
    expect(magicPacket('zz:bb:cc:dd:ee:ff'), isNull);
  });
}
