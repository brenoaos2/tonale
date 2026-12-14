import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/features/pairing/qr_scanner_page.dart';

void main() {
  testWidgets('camera permission denied shows message and settings button',
      (tester) async {
    var opened = 0;
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: CameraDeniedView(
          denied: true,
          onOpenSettings: () async => opened++,
        ),
      ),
    ));
    expect(find.textContaining('Sem permissão para usar a câmera'), findsOneWidget);
    await tester.tap(find.text('Abrir ajustes'));
    expect(opened, 1);
  });
}
