import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/features/dashboard/dashboard_constants.dart';
import 'package:painel_pc/features/dashboard/dashboard_controller.dart';
import 'package:painel_pc/features/dashboard/dashboard_page.dart';
import 'package:painel_pc/layout/layout_model.dart';
import 'package:painel_pc/layout/layout_store.dart';
import 'package:painel_pc/layout/layout_ops.dart';
import 'package:flutter/gestures.dart' show kLongPressTimeout;

import 'fakes.dart';
import 'widgets_test.dart' show seedLayouts, setSize;

GridItem _i(String id, String type, int col, int row, int cs, int rs) =>
    GridItem(id: id, type: type, col: col, row: row, colSpan: cs, rowSpan: rs);

ProviderContainer _container() {
  final c = ProviderContainer();
  addTearDown(c.dispose);
  return c;
}

DashboardController _ctl(ProviderContainer c) =>
    c.read(dashboardControllerProvider.notifier);

void main() {
  group('controller', () {
    final a = _i('a', typeGaugeCpu, 0, 0, 3, 2);
    final b = _i('b', typeRam, 3, 0, 3, 2);

    Future<ProviderContainer> loaded() async {
      await seedLayouts(landscape: [a, b], portrait: [a, b]);
      final c = _container();
      await _ctl(c).ensureLoaded(Orient.landscape);
      return c;
    }

    test('move pushes others and persists only that orientation', () async {
      final c = await loaded();
      await _ctl(c).move(Orient.landscape, 'a', 3, 0);
      final items = c.read(dashboardControllerProvider).of(Orient.landscape)!;
      expect(items.firstWhere((i) => i.id == 'a').col, 3);
      expect(items.firstWhere((i) => i.id == 'b').row, 2);
      final store = LayoutStore();
      expect((await store.load(Orient.landscape, screenDashboard)), items);
      expect((await store.load(Orient.portrait, screenDashboard)), [a, b]);
    });

    test('move clamps to grid borders', () async {
      final c = await loaded();
      await _ctl(c).move(Orient.landscape, 'b', 99, -5);
      final b2 = c.read(dashboardControllerProvider).of(Orient.landscape)!
          .firstWhere((i) => i.id == 'b');
      expect((b2.col, b2.row), (9, 0));
    });

    test('resize grows, and collision is rejected', () async {
      final c = await loaded();
      await _ctl(c).resizeBy(Orient.landscape, 'b', dCols: 1);
      var items = c.read(dashboardControllerProvider).of(Orient.landscape)!;
      expect(items.firstWhere((i) => i.id == 'b').colSpan, 4);
      await _ctl(c).resizeBy(Orient.landscape, 'a', dCols: 1);
      items = c.read(dashboardControllerProvider).of(Orient.landscape)!;
      expect(items.firstWhere((i) => i.id == 'a').colSpan, 3);
    });

    test('remove deletes item and clears selection', () async {
      final c = await loaded();
      _ctl(c).startEditing(select: 'a');
      await _ctl(c).remove(Orient.landscape, 'a');
      final st = c.read(dashboardControllerProvider);
      expect(st.of(Orient.landscape)!.map((i) => i.id), ['b']);
      expect(st.selectedId, isNull);
      expect(st.editing, isTrue);
    });

    test('changeType keeps position and size', () async {
      final c = await loaded();
      await _ctl(c).changeType(Orient.landscape, 'a', typeDisk);
      final a2 = c.read(dashboardControllerProvider).of(Orient.landscape)!.first;
      expect((a2.type, a2.col, a2.colSpan, a2.rowSpan), (typeDisk, 0, 3, 2));
    });

    test('add places in first free slot with unique id', () async {
      final c = await loaded();
      await _ctl(c).add(Orient.landscape, typeNet);
      await _ctl(c).add(Orient.landscape, typeNet);
      final items = c.read(dashboardControllerProvider).of(Orient.landscape)!;
      expect(items.map((i) => i.id).toSet().length, 4);
      expect(isValidLayout(items, 12), isTrue);
      expect(items[2].col, 6);
    });
  });

  testWidgets('long press then drag moves a widget', (tester) async {
    await seedLayouts(landscape: [
      _i('a', typeGaugeCpu, 0, 0, 3, 2),
      _i('b', typeRam, 8, 0, 3, 2),
    ]);
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    final container = ProviderContainer(overrides: connOverrides(conn));
    addTearDown(container.dispose);
    await tester.pumpWidget(UncontrolledProviderScope(
      container: container,
      child: const MaterialApp(home: Scaffold(body: DashboardPage())),
    ));
    await tester.pumpAndSettle();

    final tile = find.text('CPU');
    var g = await tester.startGesture(tester.getCenter(tile));
    await tester.pump(kLongPressTimeout + const Duration(milliseconds: 50));
    await g.up();
    await tester.pumpAndSettle();
    expect(container.read(dashboardControllerProvider).editing, isTrue);
    expect(find.text('Concluir'), findsOneWidget);

    g = await tester.startGesture(tester.getCenter(tile));
    await tester.pump(kLongPressTimeout + const Duration(milliseconds: 50));
    await g.moveBy(const Offset(4 * 66.0, 0));
    await tester.pump();
    await g.up();
    await tester.pumpAndSettle();
    final a = container.read(dashboardControllerProvider).of(Orient.landscape)!
        .firstWhere((i) => i.id == 'a');
    expect(a.col, 4);
    expect(a.row, 0);
  });

  testWidgets('rotation during edit keeps both layouts', (tester) async {
    final land = [_i('a', typeGaugeCpu, 0, 0, 3, 2), _i('b', typeRam, 3, 0, 3, 2)];
    final port = [_i('p', typeDisk, 0, 0, 3, 2)];
    await seedLayouts(landscape: land, portrait: port);
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    final container = ProviderContainer(overrides: connOverrides(conn));
    addTearDown(container.dispose);
    await tester.pumpWidget(UncontrolledProviderScope(
      container: container,
      child: const MaterialApp(home: Scaffold(body: DashboardPage())),
    ));
    await tester.pumpAndSettle();

    final ctl = container.read(dashboardControllerProvider.notifier);
    ctl.startEditing(select: 'a');
    await ctl.move(Orient.landscape, 'a', 6, 0);
    await tester.pumpAndSettle();

    setSize(tester, const Size(400, 800));
    await tester.pumpAndSettle();
    var st = container.read(dashboardControllerProvider);
    expect(st.editing, isTrue);
    expect(st.of(Orient.portrait), port);
    expect(find.text('Concluir'), findsOneWidget);

    setSize(tester, const Size(800, 400));
    await tester.pumpAndSettle();
    st = container.read(dashboardControllerProvider);
    expect(st.editing, isTrue);
    expect(st.of(Orient.landscape)!.map((i) => i.id), ['a', 'b']);
    expect(st.of(Orient.landscape)!.first.col, 6);
    final prefs = LayoutStore();
    expect(await prefs.load(Orient.portrait, screenDashboard), port);
    expect((await prefs.load(Orient.landscape, screenDashboard)).first.col, 6);
  });

  testWidgets('touch targets >= 48dp in edit mode', (tester) async {
    await seedLayouts(landscape: [_i('a', typeGaugeCpu, 0, 0, 3, 2)]);
    setSize(tester, const Size(800, 400));
    final conn = FakeConn();
    final container = ProviderContainer(overrides: connOverrides(conn));
    addTearDown(container.dispose);
    await tester.pumpWidget(UncontrolledProviderScope(
      container: container,
      child: const MaterialApp(home: Scaffold(body: DashboardPage())),
    ));
    await tester.pumpAndSettle();
    container.read(dashboardControllerProvider.notifier).startEditing(select: 'a');
    await tester.pumpAndSettle();

    final targets = [
      find.byTooltip('Adicionar widget'),
      find.byTooltip('Remover widget'),
      find.byTooltip('Trocar tipo'),
      find.byTooltip('Mais estreito'),
      find.byTooltip('Mais largo'),
      find.byTooltip('Mais baixo'),
      find.byTooltip('Mais alto'),
      find.widgetWithText(FilledButton, 'Concluir'),
    ];
    for (final f in targets) {
      final s = tester.getSize(f);
      expect(s.width, greaterThanOrEqualTo(kMinTouchTarget), reason: '$f');
      expect(s.height, greaterThanOrEqualTo(kMinTouchTarget), reason: '$f');
    }
  });

  testWidgets('add button picks a type and adds a widget', (tester) async {
    await seedLayouts(portrait: [_i('a', typeGaugeCpu, 0, 0, 3, 2)]);
    setSize(tester, const Size(400, 800));
    final conn = FakeConn();
    final container = ProviderContainer(overrides: connOverrides(conn));
    addTearDown(container.dispose);
    await tester.pumpWidget(UncontrolledProviderScope(
      container: container,
      child: const MaterialApp(home: Scaffold(body: DashboardPage())),
    ));
    await tester.pumpAndSettle();
    container.read(dashboardControllerProvider.notifier).startEditing();
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Adicionar widget'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Rede'));
    await tester.pumpAndSettle();
    final items = container.read(dashboardControllerProvider).of(Orient.portrait)!;
    expect(items.map((i) => i.type), [typeGaugeCpu, typeNet]);
    await tester.tap(find.text('Concluir'));
    await tester.pumpAndSettle();
    expect(container.read(dashboardControllerProvider).editing, isFalse);
  });
}
