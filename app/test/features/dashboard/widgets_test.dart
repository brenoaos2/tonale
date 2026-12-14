import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/app_shell.dart';
import 'package:painel_pc/connection/connection.dart';
import 'package:painel_pc/features/dashboard/dashboard_page.dart';
import 'package:painel_pc/features/dashboard/history_buffer.dart';
import 'package:painel_pc/features/dashboard/widgets/bar.dart';
import 'package:painel_pc/features/dashboard/widgets/gauge.dart';
import 'package:painel_pc/features/dashboard/widgets/line_chart.dart';
import 'package:painel_pc/features/dashboard/widgets/number.dart';
import 'package:painel_pc/layout/layout_model.dart';
import 'package:painel_pc/protocol/messages.dart';
import 'package:painel_pc/layout/layout_store.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'fakes.dart';

Widget _wrap(Widget w) => MaterialApp(home: Scaffold(body: SizedBox(width: 200, height: 200, child: w)));

GridItem _item(String id, String type, int col, int row, int cs, int rs) =>
    GridItem(id: id, type: type, col: col, row: row, colSpan: cs, rowSpan: rs);

Future<void> seedLayouts({
  List<GridItem>? landscape,
  List<GridItem>? portrait,
}) async {
  String enc(List<GridItem> l) => jsonEncode([for (final i in l) i.toJson()]);
  SharedPreferences.setMockInitialValues({
    if (landscape != null) layoutKey(Orient.landscape, screenDashboard): enc(landscape),
    if (portrait != null) layoutKey(Orient.portrait, screenDashboard): enc(portrait),
  });
}

Future<void> push(WidgetTester t, FakeConn c, MetricsMsg m) async {
  c.push(m);
  await t.pump(); // entrega o evento do stream
  await t.pump(); // reconstrói
}

void setSize(WidgetTester t, Size s) {
  t.view.physicalSize = s;
  t.view.devicePixelRatio = 1;
  addTearDown(t.view.reset);
}

Future<ProviderContainer> pumpDashboard(WidgetTester tester, FakeConn conn) async {
  final container = ProviderContainer(overrides: connOverrides(conn));
  addTearDown(container.dispose);
  await tester.pumpWidget(UncontrolledProviderScope(
    container: container,
    child: const MaterialApp(home: Scaffold(body: DashboardPage())),
  ));
  await tester.pumpAndSettle();
  return container;
}

void main() {
  testWidgets('gauge shows indisponível for null', (tester) async {
    await tester.pumpWidget(_wrap(const Gauge(title: 'CPU', fraction: null)));
    expect(find.text('indisponível'), findsOneWidget);
    expect(find.text('0%'), findsNothing);
    await tester.pumpWidget(_wrap(const NumberWidget(title: 'RAM', value: null, unit: 'GB')));
    expect(find.text('indisponível'), findsOneWidget);
    await tester.pumpWidget(_wrap(const BarWidget(fraction: null)));
    expect(find.text('indisponível'), findsOneWidget);
    await tester.pumpWidget(_wrap(const LineChartWidget(title: 'x', values: [null, null])));
    expect(find.text('indisponível'), findsOneWidget);
  });

  testWidgets('gauge shows value with PT-BR format', (tester) async {
    await tester.pumpWidget(_wrap(const Gauge(title: 'CPU', fraction: 0.38)));
    expect(find.text('38%'), findsOneWidget);
    await tester.pumpWidget(_wrap(const NumberWidget(title: 'RAM', value: 11.2, unit: 'GB')));
    expect(find.textContaining('11,2'), findsOneWidget);
  });

  testWidgets('gpu widget shows sem GPU NVIDIA when gpu null', (tester) async {
    await seedLayouts(landscape: [_item('gpu', typeGaugeGpu, 0, 0, 4, 2)]);
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    await pumpDashboard(tester, conn);
    await push(tester, conn, sampleMetrics(gpu: false));
    expect(find.text('sem GPU NVIDIA'), findsOneWidget);
  });

  testWidgets('gpu widget shows usage and VRAM when present', (tester) async {
    await seedLayouts(landscape: [_item('gpu', typeGaugeGpu, 0, 0, 6, 3)]);
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    await pumpDashboard(tester, conn);
    await push(tester, conn, sampleMetrics());
    expect(find.text('71%'), findsOneWidget);
    expect(find.textContaining('74 °C'), findsOneWidget);
    expect(find.textContaining('VRAM'), findsOneWidget);
  });

  testWidgets('cpu temp hidden when null', (tester) async {
    await seedLayouts(landscape: [_item('cpu', typeGaugeCpu, 0, 0, 4, 3)]);
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    await pumpDashboard(tester, conn);
    await push(tester, conn, sampleMetrics(temp: 62));
    expect(find.text('62 °C'), findsOneWidget);
    await push(tester, conn, sampleMetrics(temp: null));
    expect(find.textContaining('°C'), findsNothing);
    expect(find.text('38%'), findsOneWidget);
  });

  test('history keeps last 60', () {
    final h = HistoryBuffer(60);
    for (var i = 0; i < 100; i++) {
      h.add(i.toDouble());
    }
    h.add(null);
    expect(h.values.length, 60);
    expect(h.values.first, 41);
    expect(h.values.last, isNull);
  });

  testWidgets('offline shows indisponível instead of stale numbers', (tester) async {
    await seedLayouts(landscape: [_item('cpu', typeGaugeCpu, 0, 0, 4, 3)]);
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    await pumpDashboard(tester, conn);
    await push(tester, conn, sampleMetrics());
    expect(find.text('38%'), findsOneWidget);
    conn.setState(ConnState.offline);
    await tester.pump();
    await tester.pump();
    expect(find.text('indisponível'), findsOneWidget);
  });

  testWidgets('dashboard subscribes on show and unsubscribes on hide/background',
      (tester) async {
    await seedLayouts();
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    final container = ProviderContainer(overrides: connOverrides(conn));
    addTearDown(container.dispose);
    await tester.pumpWidget(UncontrolledProviderScope(
      container: container,
      child: MaterialApp(home: AppShell(tabs: [
        dashboardTab,
        placeholderTab(tabDeck, 'Deck', Icons.grid_view),
        placeholderTab(tabSettings, 'Ajustes', Icons.settings),
      ])),
    ));
    await tester.pump();
    await tester.pump();
    expect(conn.calls, ['sub:metrics']);

    await tester.tap(find.byKey(menuButtonKey));
    await tester.pump();
    await tester.tap(find.text('Deck'));
    await tester.pump();
    expect(conn.calls, ['sub:metrics', 'unsub:metrics']);

    await tester.tap(find.byKey(menuButtonKey));
    await tester.pump();
    await tester.tap(find.text('Painel'));
    await tester.pump();
    await tester.pump(); // o carrossel volta para o painel no quadro seguinte
    expect(conn.calls.last, 'sub:metrics');

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump();
    expect(conn.calls.last, 'unsub:metrics');

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
    expect(conn.calls.last, 'sub:metrics');
    expect(conn.calls.where((c) => c == 'sub:metrics').length, 3);
  });

  testWidgets('portrait and landscape render with their own layouts', (tester) async {
    await seedLayouts(
      landscape: [_item('a', typeGaugeCpu, 0, 0, 4, 2)],
      portrait: [_item('b', typeRam, 0, 0, 6, 2), _item('c', typeDisk, 0, 2, 3, 2)],
    );
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    await pumpDashboard(tester, conn);
    await push(tester, conn, sampleMetrics());
    expect(find.text('CPU'), findsOneWidget);
    expect(find.text('RAM'), findsNothing);

    setSize(tester, const Size(400, 800));
    await tester.pump();
    await tester.pump();
    await tester.pump();
    expect(find.text('CPU'), findsNothing);
    expect(find.text('RAM'), findsOneWidget);
    expect(find.text('DISCO ↓'), findsOneWidget);
  });
}
