import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/features/dashboard/dashboard_grid.dart';
import 'package:painel_pc/features/dashboard/speed_test.dart';
import 'package:painel_pc/layout/layout_model.dart';

// O widget sozinho não basta: é a moldura do painel que entrega o toque.
void main() {
  testWidgets('tocar no widget dentro do painel mede e mostra que mede', (
    t,
  ) async {
    final calls = <String>[];
    final pending = Completer<SpeedResult?>();
    await t.pumpWidget(
      ProviderScope(
        overrides: [
          speedFetchProvider.overrideWithValue((method) {
            calls.add(method);
            if (method == 'GET') {
              return Future.value(SpeedResult(100, 50, 9, DateTime.now()));
            }
            return pending.future;
          }),
        ],
        child: const MaterialApp(
          home: Scaffold(
            body: DashboardGrid(
              orient: Orient.landscape,
              items: [
                GridItem(
                  id: 's',
                  type: typeSpeed,
                  col: 0,
                  row: 0,
                  colSpan: 6,
                  rowSpan: 2,
                ),
              ],
            ),
          ),
        ),
      ),
    );
    await t.pump();
    await t.tap(find.byType(SpeedTestWidget));
    await t.pump();

    expect(calls, ['GET', 'POST']);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(find.textContaining('medindo'), findsOneWidget);

    pending.complete(SpeedResult(200, 80, 9, DateTime.now()));
    await t.pumpAndSettle();
    expect(find.byType(CircularProgressIndicator), findsNothing);
    expect(find.textContaining('200'), findsOneWidget);
  });
}
