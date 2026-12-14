import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/app_shell.dart';
import 'package:painel_pc/connection/connection.dart';
import 'package:painel_pc/features/dashboard/dashboard_constants.dart';
import 'package:painel_pc/features/dashboard/metrics_feed.dart';

import 'fakes.dart';

final _tabs = [
  placeholderTab(tabDashboard, 'Painel', Icons.dashboard),
  placeholderTab(tabDeck, 'Deck', Icons.grid_view),
  placeholderTab(tabSettings, 'Ajustes', Icons.settings),
];

Future<ProviderContainer> _pump(
  WidgetTester tester,
  FakeConn conn, {
  bool paired = true,
  PairAction? pair,
}) async {
  final container = ProviderContainer(overrides: [
    ...connOverrides(conn, paired: paired),
    if (pair != null) pairActionProvider.overrideWithValue(pair),
  ]);
  addTearDown(container.dispose);
  await tester.pumpWidget(UncontrolledProviderScope(
    container: container,
    child: MaterialApp(home: AppShell(tabs: _tabs)),
  ));
  await tester.pump();
  return container;
}

void _size(WidgetTester t, Size s) {
  t.view.physicalSize = s;
  t.view.devicePixelRatio = 1;
  addTearDown(t.view.reset);
}

void main() {
  testWidgets('menu is hidden until the icon is tapped', (tester) async {
    _size(tester, const Size(800, 400));
    final container = await _pump(tester, FakeConn());
    expect(find.byType(NavigationRail), findsNothing);
    expect(find.byType(NavigationBar), findsNothing);
    await tester.tap(find.byKey(menuButtonKey));
    await tester.pump();
    expect(find.byType(NavigationRail), findsOneWidget);
    await tester.tap(find.text('Deck'));
    await tester.pump();
    expect(container.read(activeTabProvider), tabDeck);
    expect(find.byType(NavigationRail), findsNothing);
  });

  testWidgets('menu opens by swiping from the edge and closes outside', (
    tester,
  ) async {
    _size(tester, const Size(800, 400));
    await _pump(tester, FakeConn());
    await tester.dragFrom(const Offset(5, 200), const Offset(120, 0));
    await tester.pump();
    expect(find.byType(NavigationRail), findsOneWidget);
    await tester.tapAt(const Offset(700, 200));
    await tester.pump();
    expect(find.byType(NavigationRail), findsNothing);
  });

  testWidgets('portrait menu comes from the bottom edge', (tester) async {
    _size(tester, const Size(400, 800));
    await _pump(tester, FakeConn());
    await tester.dragFrom(const Offset(200, 795), const Offset(0, -120));
    await tester.pump();
    expect(find.byType(NavigationBar), findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pump();
    expect(find.byType(NavigationBar), findsNothing);
  });

  testWidgets('connection indicator reflects states', (tester) async {
    _size(tester, const Size(800, 400));
    final conn = FakeConn();
    await _pump(tester, conn);
    const expected = {
      ConnState.online: 'Online',
      ConnState.connecting: 'Conectando…',
      ConnState.reconnecting: 'Reconectando…',
      ConnState.offline: 'Offline',
      ConnState.versionMismatch: 'Versão incompatível',
      ConnState.revoked: 'Acesso revogado',
      ConnState.certChanged: 'Certificado mudou',
    };
    for (final e in expected.entries) {
      conn.setState(e.key);
      await tester.pump();
      await tester.pump();
      expect(find.text(e.value), findsWidgets, reason: '${e.key}');
    }
  });

  testWidgets('unpaired shows pair CTA', (tester) async {
    _size(tester, const Size(800, 400));
    var calls = 0;
    await _pump(tester, FakeConn(initial: ConnState.offline),
        paired: false, pair: (_) async {
      calls++;
      return null;
    });
    await tester.pump();
    expect(find.text('Parear com o PC'), findsOneWidget);
    await tester.tap(find.text('Parear com o PC'));
    await tester.pump();
    expect(calls, 1);
  });

  testWidgets('paired hides pair CTA', (tester) async {
    _size(tester, const Size(800, 400));
    await _pump(tester, FakeConn());
    await tester.pump();
    expect(find.text('Parear com o PC'), findsNothing);
  });

  testWidgets('touch targets >= 48dp', (tester) async {
    _size(tester, const Size(800, 400));
    await _pump(tester, FakeConn(initial: ConnState.offline), paired: false);
    await tester.pump();
    final button = tester.getSize(find.byType(FilledButton));
    expect(button.height, greaterThanOrEqualTo(kMinTouchTarget));
    expect(button.width, greaterThanOrEqualTo(kMinTouchTarget));
    final menu = tester.getSize(find.byKey(menuButtonKey));
    expect(menu.height, greaterThanOrEqualTo(kMinTouchTarget));
    expect(menu.width, greaterThanOrEqualTo(kMinTouchTarget));
    await tester.tap(find.byKey(menuButtonKey));
    await tester.pump();
    for (final label in ['Painel', 'Deck', 'Ajustes']) {
      final rect = tester.getSemantics(find.text(label)).rect;
      expect(rect.height, greaterThanOrEqualTo(kMinTouchTarget), reason: label);
      expect(rect.width, greaterThanOrEqualTo(kMinTouchTarget), reason: label);
    }
  });

  testWidgets('metrics unsubscribes in background after a tab round trip', (
    tester,
  ) async {
    _size(tester, const Size(800, 400));
    final conn = FakeConn();
    final container = await _pump(tester, conn);
    final sub = container.listen(metricsFeedProvider, (_, _) {});
    addTearDown(sub.close);
    final tabs = container.read(activeTabProvider.notifier);
    tabs.select(tabDeck);
    await tester.pump();
    tabs.select(tabDashboard);
    await tester.pump();
    conn.calls.clear();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump();
    expect(conn.calls, ['unsub:metrics']);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
  });
}
