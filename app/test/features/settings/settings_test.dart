import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/app_shell.dart';
import 'package:painel_pc/connection/connection.dart';
import 'package:painel_pc/connection/discovery.dart';
import 'package:painel_pc/connection/rediscovery.dart';
import 'package:painel_pc/features/dashboard/metrics_feed.dart';
import 'package:painel_pc/features/settings/desk_mode.dart';
import 'package:painel_pc/features/settings/pixel_shift.dart';
import 'package:painel_pc/features/settings/settings.dart';
import 'package:painel_pc/features/settings/settings_page.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../dashboard/fakes.dart';

class _FakeScreen implements ScreenPort {
  final calls = <String>[];

  @override
  Future<void> keepAwake(bool on) async => calls.add('awake:$on');

  @override
  Future<void> immersive(bool on) async => calls.add('immersive:$on');
}

class _Conn extends FakeConn {
  final addresses = <String>[];

  @override
  Future<bool> useAddress(String host, {int? port}) async {
    addresses.add('$host:$port');
    return true;
  }
}

ProviderContainer _container({
  Settings initial = const Settings(),
  FakeConn? conn,
  ScreenPort? screen,
}) {
  final c = ProviderContainer(
    overrides: [
      initialSettingsProvider.overrideWithValue(initial),
      ...connOverrides(conn ?? FakeConn()),
      if (screen != null) screenPortProvider.overrideWithValue(screen),
    ],
  );
  addTearDown(c.dispose);
  return c;
}

void main() {
  const tick = Duration(milliseconds: 1);
  setUp(() => SharedPreferences.setMockInitialValues({}));

  test('default orientation is landscape', () async {
    final s = await loadSettings();
    expect(s.orientation, OrientationMode.landscape);
    expect(orientationsFor(s.orientation), [
      DeviceOrientation.landscapeLeft,
      DeviceOrientation.landscapeRight,
    ]);
    expect(orientationsFor(OrientationMode.auto), DeviceOrientation.values);
  });

  test('rate setting clamps to 0.5..5', () {
    expect(const Settings().copyWith(hz: 0).hz, 0.5);
    expect(const Settings().copyWith(hz: 99).hz, 5);
    expect(const Settings().copyWith(hz: double.nan).hz, 1);
  });

  test('settings persist and corrupted values fall back', () async {
    final c = _container();
    await c
        .read(settingsProvider.notifier)
        .set(const Settings().copyWith(hz: 2, deskMode: true));
    final back = await loadSettings();
    expect((back.hz, back.deskMode), (2, true));
    SharedPreferences.setMockInitialValues({settingsKey: '{"hz":"x"'});
    expect((await loadSettings()).hz, 1);
  });

  test('pixelShiftFor stays within bounds and changes over time', () {
    final seen = <Offset>{};
    for (var m = 0; m < 30; m++) {
      final o = pixelShiftFor(Duration(minutes: m));
      expect(o.dx.abs(), lessThanOrEqualTo(kMaxPixelShift));
      expect(o.dy.abs(), lessThanOrEqualTo(kMaxPixelShift));
      seen.add(o);
    }
    expect(seen.length, greaterThan(4));
    expect(pixelShiftFor(Duration.zero), pixelShiftFor(Duration.zero));
  });

  testWidgets('changing rate resubscribes metrics', (tester) async {
    final conn = FakeConn();
    final c = _container(conn: conn);
    final sub = c.listen(metricsFeedProvider, (_, _) {});
    addTearDown(sub.close);
    conn.calls.clear();
    await c
        .read(settingsProvider.notifier)
        .set(const Settings().copyWith(hz: 2));
    await tester.pump(tick);
    expect(conn.calls, ['unsub:metrics', 'sub:metrics']);
  });

  testWidgets('desk mode keeps screen awake and dims after timeout', (
    tester,
  ) async {
    final screen = _FakeScreen();
    var taps = 0;
    final c = _container(
      initial: const Settings().copyWith(deskMode: true, dimMinutes: 1),
      screen: screen,
    );
    await tester.pumpWidget(
      UncontrolledProviderScope(
        container: c,
        child: MaterialApp(
          home: DeskMode(
            child: Center(
              child: FilledButton(
                onPressed: () => taps++,
                child: const Text('ação'),
              ),
            ),
          ),
        ),
      ),
    );
    expect(screen.calls, ['awake:true', 'immersive:true']);
    expect(find.byKey(dimOverlayKey), findsNothing);
    await tester.pump(const Duration(seconds: 61));
    expect(find.byKey(dimOverlayKey), findsOneWidget);
    // O primeiro toque só acorda; não aciona o botão por baixo.
    await tester.tapAt(tester.getCenter(find.text('ação')));
    await tester.pump();
    expect(find.byKey(dimOverlayKey), findsNothing);
    expect(taps, 0);
    await tester.tap(find.text('ação'));
    expect(taps, 1);
    await c.read(settingsProvider.notifier).set(const Settings());
    await tester.pump();
    expect(screen.calls.sublist(2), ['awake:false', 'immersive:false']);
    await tester.pump(const Duration(minutes: 5));
    expect(find.byKey(dimOverlayKey), findsNothing);
  });

  testWidgets('pixel shift moves content only when enabled', (tester) async {
    Future<Offset> where(Settings s, Duration wait) async {
      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: _container(initial: s),
          child: const MaterialApp(
            home: PixelShift(child: SizedBox.expand(key: Key('x'))),
          ),
        ),
      );
      await tester.pump(wait);
      final pos = tester.getTopLeft(find.byKey(const Key('x')));
      await tester.pumpWidget(const SizedBox());
      return pos;
    }

    const off = Settings(oledProtection: false);
    expect(await where(off, const Duration(minutes: 3)), Offset.zero);
    expect(
      await where(const Settings(), Duration.zero),
      isNot(await where(const Settings(), const Duration(minutes: 3))),
    );
  });

  testWidgets('pixel shift margin follows the theme background', (
    tester,
  ) async {
    await tester.pumpWidget(
      UncontrolledProviderScope(
        container: _container(),
        child: MaterialApp(
          theme: ThemeData(scaffoldBackgroundColor: Colors.white),
          home: const PixelShift(child: SizedBox.expand()),
        ),
      ),
    );
    final box = tester.widget<ColoredBox>(
      find.descendant(
        of: find.byType(PixelShift),
        matching: find.byType(ColoredBox),
      ),
    );
    expect(box.color, Colors.white);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('rediscovery tries found servers only while reconnecting', (
    tester,
  ) async {
    final found = StreamController<DiscoveredServer>.broadcast();
    addTearDown(found.close);
    final conn = _Conn();
    final c = ProviderContainer(
      overrides: [
        ...connOverrides(conn),
        discoveryProvider.overrideWithValue(() => found.stream),
      ],
    );
    addTearDown(c.dispose);
    final sub = c.listen(rediscoveryProvider, (_, _) {});
    addTearDown(sub.close);
    const server = DiscoveredServer(host: '10.0.0.9', port: 47821);
    found.add(server);
    await tester.pump();
    expect(conn.addresses, isEmpty);
    conn.setState(ConnState.reconnecting);
    await tester.pump(tick);
    await tester.pump(tick);
    found.add(server);
    await tester.pump(tick);
    expect(conn.addresses, ['10.0.0.9:47821']);
  });

  group('page', () {
    Future<ProviderContainer> pump(WidgetTester tester, FakeConn conn) async {
      tester.view.physicalSize = const Size(822, 1400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final c = _container(conn: conn);
      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: c,
          child: const MaterialApp(home: Scaffold(body: SettingsPage())),
        ),
      );
      await tester.pumpAndSettle();
      return c;
    }

    testWidgets('changes orientation, desk mode and theme mode', (
      tester,
    ) async {
      final c = await pump(tester, FakeConn());
      await tester.tap(find.text('Vertical'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Modo mesa'));
      await tester.pumpAndSettle();
      final s = c.read(settingsProvider);
      expect((s.orientation, s.deskMode), (OrientationMode.portrait, true));
      await tester.tap(find.text('Claro'));
      await tester.pumpAndSettle();
      expect(
        (await SharedPreferences.getInstance()).getString('theme.spec.v1'),
        contains('"mode":"light"'),
      );
    });

    testWidgets('edit widgets goes to the dashboard', (tester) async {
      final c = await pump(tester, FakeConn());
      c.read(activeTabProvider.notifier).select(tabSettings);
      await tester.tap(find.text('Editar widgets do painel'));
      await tester.pump();
      expect(c.read(activeTabProvider), tabDashboard);
    });

    testWidgets('manual address reconnects a paired server', (tester) async {
      final conn = _Conn();
      await pump(tester, conn);
      await tester.tap(find.text('Endereço manual'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField), '192.168.0.10:5000');
      await tester.tap(find.text('Conectar'));
      await tester.pumpAndSettle();
      expect(conn.addresses, ['192.168.0.10:5000']);
    });
  });

  test('parseAddress accepts host with optional port', () {
    expect(parseAddress('10.0.0.1'), (host: '10.0.0.1', port: null));
    expect(parseAddress(' pc.local:80 '), (host: 'pc.local', port: 80));
    expect(parseAddress(''), isNull);
    expect(parseAddress('a:0'), isNull);
    expect(parseAddress('a:b'), isNull);
  });
}
