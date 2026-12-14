import 'dart:async';
import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/app_shell.dart';
import 'package:painel_pc/features/deck/deck_model.dart';
import 'package:painel_pc/features/deck/deck_api.dart';
import 'package:painel_pc/features/deck/deck_constants.dart';
import 'package:painel_pc/features/deck/deck_controller.dart';
import 'package:painel_pc/layout/layout_model.dart';
import 'package:painel_pc/protocol/messages.dart';

import 'fakes.dart';

Future<void> settle(WidgetTester t) async {
  await t.pump();
  await t.pump();
}

const _onePixelPng =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==';

void main() {
  testWidgets('tap sends only action id', (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'act1', label: 'Firefox')]);
    final api = FakeDeckApi();
    await pumpDeck(tester, api);
    await tester.tap(button('Firefox'));
    await settle(tester);
    expect(api.runs, [(id: 'act1', arg: null, force: false)]);
    expect(api.creates, isEmpty);
  });

  testWidgets('factory button creates its action on first tap', (tester) async {
    await seed(landscape: [btn('mute', 0, 0, type: typeMute, label: 'Mudo')]);
    final api = FakeDeckApi();
    final c = await pumpDeck(tester, api);
    await tester.tap(button('Mudo'));
    await settle(tester);
    expect(api.creates, ['audio:mute']);
    expect(api.runs.single.id, 'new-1');
    expect(c.read(deckControllerProvider).of(Orient.landscape)!.single.config['actionId'],
        'new-1');
  });

  testWidgets('volume button sends absolute arg from state', (tester) async {
    await seed(landscape: [
      btn('v', 0, 0, actionId: 'vol', kind: 'volume', label: 'Vol +')
          .withStep(5),
    ]);
    final api = FakeDeckApi();
    await pumpDeck(tester, api);
    api.push({'vol': const DeckState(active: false, value: 40, approval: 'ok')},
        full: true);
    await settle(tester);
    await tester.tap(button('Vol +'));
    await settle(tester);
    expect(api.runs.single.arg, '45');
  });

  testWidgets('pending shows waiting state then approved updates',
      (tester) async {
    await seed(landscape: [btn('u', 0, 0, actionId: 'act2', kind: 'url', label: 'Site')]);
    final api = FakeDeckApi();
    await pumpDeck(tester, api);
    api.push({'act2': const DeckState(active: false, approval: 'pending')},
        full: true);
    await settle(tester);
    expect(find.text('aguardando aprovação no PC'), findsOneWidget);
    await tester.tap(button('Site'));
    await settle(tester);
    expect(api.runs, isEmpty); // pendente não executa
    api.push({'act2': idle});
    await settle(tester);
    expect(find.text('aguardando aprovação no PC'), findsNothing);
    await tester.tap(button('Site'));
    await settle(tester);
    expect(api.runs.single.id, 'act2');
  });

  testWidgets('runres pending marks the button waiting', (tester) async {
    await seed(landscape: [btn('u', 0, 0, actionId: 'act2', kind: 'url', label: 'Site')]);
    final api = FakeDeckApi()
      ..onRun = (c) async => RunRes(id: c.id, ok: false, code: RunCode.pending);
    await pumpDeck(tester, api);
    await tester.tap(button('Site'));
    await settle(tester);
    expect(find.text('aguardando aprovação no PC'), findsOneWidget);
    api.push({'act2': idle});
    await settle(tester);
    expect(find.text('aguardando aprovação no PC'), findsNothing);
  });

  testWidgets('rejected shows recusado', (tester) async {
    await seed(landscape: [btn('u', 0, 0, actionId: 'act2', kind: 'url', label: 'Site')]);
    final api = FakeDeckApi();
    final c = await pumpDeck(tester, api);
    api.push({'act2': const DeckState(active: false, approval: 'pending')},
        full: true);
    await settle(tester);
    api.push({'act2': const DeckState(active: false, approval: 'rejected')});
    await settle(tester);
    expect(find.text('recusado no PC'), findsOneWidget);
    await tester.tap(find.byTooltip('Remover botão'));
    await settle(tester);
    expect(find.text('Site'), findsNothing);
    expect(c.read(deckControllerProvider).of(Orient.landscape), isEmpty);
  });

  testWidgets('unavailable shows warning', (tester) async {
    await seed(landscape: [
      btn('h', 0, 0, actionId: 'hk', kind: 'hotkey', label: 'Atalho'),
      btn('a', 1, 0, actionId: 'ap', label: 'App'),
    ]);
    final api = FakeDeckApi()
      ..onRun =
          (c) async => RunRes(id: c.id, ok: false, code: RunCode.unavailable);
    await pumpDeck(tester, api);
    api.push({
      'hk': const DeckState(active: false, approval: 'ok', unavailable: true),
      'ap': idle,
    }, full: true);
    await settle(tester);
    expect(find.text('indisponível neste momento'), findsOneWidget);
    await tester.tap(button('Atalho'));
    await settle(tester);
    expect(api.runs, isEmpty); // desativado
    await tester.tap(button('App'));
    await settle(tester);
    expect(find.text('indisponível neste momento'), findsNWidgets(2));
  });

  testWidgets('denied and failed runres show a warning', (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'App')]);
    final api = FakeDeckApi()
      ..onRun = (c) async => RunRes(id: c.id, ok: false, code: RunCode.failed);
    await pumpDeck(tester, api);
    await tester.tap(button('App'));
    await settle(tester);
    expect(find.text('falhou ao executar'), findsOneWidget);
  });

  testWidgets('active state highlighted', (tester) async {
    await seed(landscape: [
      btn('a', 0, 0, actionId: 'ap', label: 'App'),
      btn('b', 1, 0, actionId: 'bp', label: 'Outro'),
    ]);
    final api = FakeDeckApi();
    await pumpDeck(tester, api);
    api.push({'ap': active, 'bp': idle}, full: true);
    await settle(tester);
    final scheme = Theme.of(tester.element(button('App'))).colorScheme;
    Color? colorOf(String label) => tester
        .widget<Material>(find
            .ancestor(of: button(label), matching: find.byType(Material))
            .first)
        .color;
    expect(colorOf('App'), scheme.primaryContainer);
    expect(colorOf('Outro'), isNot(scheme.primaryContainer));
  });

  testWidgets('tapping an open app never offers to close it', (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'Steam')]);
    final api = FakeDeckApi()
      ..onRun = (c) async => RunRes(id: c.id, ok: false, code: RunCode.failed);
    await pumpDeck(tester, api);
    api.push({'ap': active}, full: true);
    await settle(tester);

    await tester.tap(button('Steam'));
    await settle(tester);
    expect(api.runs.single, (id: 'ap', arg: null, force: false));
    expect(find.byType(AlertDialog), findsNothing);
  });

  testWidgets('holding an open app closes it after confirmation', (
    tester,
  ) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'Steam')]);
    final api = FakeDeckApi()
      ..onRun = (c) async => c.force
          ? RunRes(id: c.id, ok: true)
          : RunRes(id: c.id, ok: false, code: RunCode.failed);
    final container = await pumpDeck(tester, api);
    api.push({'ap': active}, full: true);
    await settle(tester);

    await tester.longPress(button('Steam'));
    await settle(tester);
    expect(find.text('Fechar Steam?'), findsOneWidget);
    await tester.tap(find.text('Cancelar'));
    await settle(tester);
    expect(api.runs, isEmpty);

    await tester.longPress(button('Steam'));
    await settle(tester);
    await tester.tap(find.widgetWithText(FilledButton, 'Fechar'));
    await settle(tester);
    expect(api.runs.single, (id: 'ap', arg: 'close', force: false));
    await tester.tap(find.widgetWithText(FilledButton, 'Forçar fechamento'));
    await settle(tester);
    expect(api.runs.last, (id: 'ap', arg: 'close', force: true));
    expect(container.read(deckControllerProvider).editing, isFalse);
  });

  testWidgets('holding a closed app does nothing', (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'Steam')]);
    final api = FakeDeckApi();
    final container = await pumpDeck(tester, api);
    api.push({'ap': idle}, full: true);
    await settle(tester);

    await tester.longPress(button('Steam'));
    await settle(tester);
    expect(find.byType(AlertDialog), findsNothing);
    expect(api.runs, isEmpty);
    expect(container.read(deckControllerProvider).editing, isFalse);
  });

  testWidgets('unavailable shows the reason the PC gave', (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'Steam')]);
    final api = FakeDeckApi()
      ..onRun = (c) async => RunRes(
        id: c.id,
        ok: false,
        code: RunCode.unavailable,
        msg: 'não dá para trazer para a frente',
      );
    await pumpDeck(tester, api);
    api.push({'ap': active}, full: true);
    await settle(tester);
    await tester.tap(button('Steam'));
    await settle(tester);
    expect(find.text('não dá para trazer para a frente'), findsOneWidget);
  });

  testWidgets('close timeout also offers force', (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'Steam')]);
    final api = FakeDeckApi()..onRun = (c) => Future.error(TimeoutException('x'));
    await pumpDeck(tester, api);
    api.push({'ap': active}, full: true);
    await settle(tester);
    await tester.longPress(button('Steam'));
    await settle(tester);
    await tester.tap(find.widgetWithText(FilledButton, 'Fechar'));
    await settle(tester);
    expect(find.text('Forçar fechamento?'), findsOneWidget);
  });

  testWidgets('app button shows the PC icon instead of the label', (
    tester,
  ) async {
    await seed(
      landscape: [
        btn('a', 0, 0, actionId: 'ap', label: 'Steam'),
        btn('b', 1, 0, actionId: 'sem', label: 'Outro'),
      ],
    );
    final api = FakeDeckApi()..icons['ap'] = base64Decode(_onePixelPng);
    await pumpDeck(tester, api);
    api.push({'ap': idle, 'sem': idle}, full: true);
    await settle(tester);
    await settle(tester);

    expect(find.byType(Image), findsOneWidget);
    expect(find.text('Steam'), findsNothing);
    expect(find.text('Outro'), findsOneWidget);
    expect(api.iconCalls..sort(), ['ap', 'sem']);
  });

  Color colorOfButton(WidgetTester t, String label) =>
      t.widget<Material>(
        find.ancestor(of: button(label), matching: find.byType(Material)).first,
      ).color!;

  testWidgets('open app in background gets a muted colour', (tester) async {
    await seed(
      landscape: [
        btn('a', 0, 0, actionId: 'f', label: 'Frente'),
        btn('b', 1, 0, actionId: 'g', label: 'Fundo'),
        btn('c', 2, 0, actionId: 'h', label: 'Fechado'),
      ],
    );
    final api = FakeDeckApi();
    await pumpDeck(tester, api);
    api.push({'f': active, 'g': background, 'h': idle}, full: true);
    await settle(tester);
    final colors = {
      colorOfButton(tester, 'Frente'),
      colorOfButton(tester, 'Fundo'),
      colorOfButton(tester, 'Fechado'),
    };
    expect(colors.length, 3);
  });

  testWidgets('tap lights up at once and reverts without confirmation', (
    tester,
  ) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'Steam')]);
    final pending = Completer<RunRes>();
    final api = FakeDeckApi()..onRun = (c) => pending.future;
    await pumpDeck(tester, api);
    api.push({'ap': idle}, full: true);
    await settle(tester);
    final off = colorOfButton(tester, 'Steam');

    await tester.tap(button('Steam'));
    await tester.pump();
    final on = colorOfButton(tester, 'Steam');
    expect(on, isNot(off));
    pending.complete(const RunRes(id: 'ap', ok: true));
    await settle(tester);
    expect(colorOfButton(tester, 'Steam'), on, reason: 'espera o PC abrir');
    await tester.pump(const Duration(seconds: 7));
    expect(colorOfButton(tester, 'Steam'), off);
  });

  testWidgets('failed run reverts the light immediately', (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'Steam')]);
    final api = FakeDeckApi()
      ..onRun = (c) async => RunRes(id: c.id, ok: false, code: RunCode.failed);
    await pumpDeck(tester, api);
    api.push({'ap': idle}, full: true);
    await settle(tester);
    final off = colorOfButton(tester, 'Steam');
    await tester.tap(button('Steam'));
    await settle(tester);
    expect(colorOfButton(tester, 'Steam'), off);
  });

  testWidgets('buttons without state flash for a moment', (tester) async {
    await seed(
      landscape: [btn('a', 0, 0, actionId: 'n', label: 'Próx', kind: 'media')],
    );
    final api = FakeDeckApi();
    await pumpDeck(tester, api);
    api.push({'n': idle}, full: true);
    await settle(tester);
    final off = colorOfButton(tester, 'Próx');
    await tester.tap(button('Próx'));
    await tester.pump();
    expect(colorOfButton(tester, 'Próx'), isNot(off));
    await tester.pump(const Duration(milliseconds: 400));
    expect(colorOfButton(tester, 'Próx'), off);
  });

  testWidgets('deck subscribes only while visible', (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'ap', label: 'App')]);
    final api = FakeDeckApi();
    final c = await pumpDeck(tester, api, visible: false);
    expect(api.calls, isEmpty);
    c.read(activeTabProvider.notifier).select(tabDeck);
    await settle(tester);
    expect(api.calls, ['sub:deck']);
    c.read(activeTabProvider.notifier).select(tabDashboard);
    await settle(tester);
    expect(api.calls, ['sub:deck', 'unsub:deck']);
    c.read(activeTabProvider.notifier).select(tabDeck);
    await settle(tester);
    expect(api.calls, ['sub:deck', 'unsub:deck', 'sub:deck']);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await settle(tester);
    expect(api.calls.last, 'unsub:deck');
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await settle(tester);
    expect(api.calls.last, 'sub:deck');
    expect(api.calls.length, 5);
  });

  testWidgets('full states replace and missing action is flagged',
      (tester) async {
    await seed(landscape: [btn('a', 0, 0, actionId: 'gone', label: 'App')]);
    final api = FakeDeckApi();
    await pumpDeck(tester, api);
    api.push({'other': idle}, full: true);
    await settle(tester);
    expect(find.text('removido no PC'), findsOneWidget);
    expect(find.byTooltip('Remover botão'), findsOneWidget);
  });

  testWidgets('touch targets >= 48dp (72dp landscape)', (tester) async {
    final items = [
      btn('a', 0, 0, actionId: 'a', label: 'A'),
      btn('b', 1, 0, actionId: 'b', label: 'B'),
    ];
    for (final landscape in [true, false]) {
      await seed(landscape: items, portrait: items);
      final api = FakeDeckApi();
      final c = await pumpDeck(tester, api,
          size: landscape ? landscapeSize : portraitSize);
      final min = landscape ? kDeckMinButtonLandscape : kDeckMinTouch;
      for (final l in ['A', 'B']) {
        final s = tester.getSize(button(l));
        expect(s.width, greaterThanOrEqualTo(min));
        expect(s.height, greaterThanOrEqualTo(min));
      }
      expect(tester.getSize(find.text('Editar')).height, greaterThan(0));
      expect(tester.getSize(find.byType(TextButton)).height,
          greaterThanOrEqualTo(kDeckMinTouch));
      c.read(deckControllerProvider.notifier).startEditing();
      await settle(tester);
      for (final f in [find.byTooltip('Adicionar botão'), find.byTooltip('Remover botão')]) {
        for (final e in f.evaluate()) {
          final s = e.renderObject!.paintBounds.size;
          expect(s.width, greaterThanOrEqualTo(kDeckMinTouch));
          expect(s.height, greaterThanOrEqualTo(kDeckMinTouch));
        }
      }
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('connection ids are exposed to pending creation', (tester) async {
    // CreatePending guarda a ação como pendente e mostra o botão aguardando.
    await seed(landscape: <GridItem>[]);
    final api = FakeDeckApi()..onCreate = (_, _) => const CreatePending('p1');
    final c = await pumpDeck(tester, api);
    final msg = await c.read(deckRunnerProvider).addPicked(
          Orient.landscape,
          const PickedAction(
            item: 'url',
            kind: 'url',
            label: 'Site',
            icon: 'link',
            params: {'url': 'https://a.com'},
          ),
        );
    await settle(tester);
    expect(msg, contains('Aprove'));
    expect(find.text('aguardando aprovação no PC'), findsOneWidget);
  });
}
