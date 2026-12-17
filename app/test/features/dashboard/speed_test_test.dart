import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/features/dashboard/speed_test.dart';

Future<void> _pump(WidgetTester t, SpeedFetch fetch) => t.pumpWidget(
  ProviderScope(
    overrides: [speedFetchProvider.overrideWithValue(fetch)],
    child: const MaterialApp(
      home: Scaffold(
        body: SizedBox(width: 400, height: 140, child: SpeedTestWidget()),
      ),
    ),
  ),
);

void main() {
  testWidgets('mede sozinho sem resultado recente, depois de hora em hora', (
    t,
  ) async {
    final calls = <String>[];
    await _pump(t, (method) async {
      calls.add(method);
      if (method == 'GET') return null;
      return SpeedResult(250.4, 48.25, 12, DateTime(2026, 1, 1, 9, 5));
    });
    await t.pumpAndSettle();
    expect(calls, ['GET', 'POST']);
    expect(find.text('↓ 250   ↑ 48.3'), findsOneWidget);
    expect(find.text('Mb/s · ping 12 ms · 09:05'), findsOneWidget);

    await t.pump(const Duration(minutes: 59));
    expect(calls, hasLength(2));
    await t.pump(const Duration(minutes: 1));
    expect(calls, ['GET', 'POST', 'POST']);
  });

  testWidgets('com resultado recente só mede ao tocar', (t) async {
    final calls = <String>[];
    await _pump(t, (method) async {
      calls.add(method);
      return SpeedResult(100, 50, 9, DateTime.now());
    });
    await t.pumpAndSettle();
    expect(calls, ['GET']);
    await t.tap(find.byIcon(Icons.refresh));
    await t.pumpAndSettle();
    expect(calls, ['GET', 'POST']);
  });

  testWidgets('avisa quando o teste falha', (t) async {
    await _pump(t, (method) async {
      if (method == 'GET') return null;
      throw Exception('sem internet');
    });
    await t.pumpAndSettle();
    expect(find.text('Mb/s · o teste falhou'), findsOneWidget);
  });
}
