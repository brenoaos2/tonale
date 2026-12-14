import 'package:flutter/gestures.dart' show kLongPressTimeout;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/features/deck/catalog_pager.dart';
import 'package:painel_pc/features/deck/deck_api.dart';
import 'package:painel_pc/features/deck/deck_controller.dart';
import 'package:painel_pc/features/deck/deck_model.dart';
import 'package:painel_pc/features/deck/deck_validation.dart';
import 'package:painel_pc/layout/layout_model.dart';
import 'package:painel_pc/layout/layout_store.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'fakes.dart';

Future<void> settle(WidgetTester t) async {
  await t.pump();
  await t.pump();
}

DeckController ctl(ProviderContainer c) =>
    c.read(deckControllerProvider.notifier);

void main() {
  group('pure ops', () {
    final a = btn('a', 0, 0, actionId: '1');
    final b = btn('b', 1, 0, actionId: '2');

    test('move clamps to deck columns and pushes', () {
      final r = moveButton([a, b], 'a', 99, -3, Orient.portrait)!;
      expect(r.firstWhere((i) => i.id == 'a').col, 2);
      expect(r.firstWhere((i) => i.id == 'a').row, 0);
      final p = moveButton([a, b], 'a', 1, 0, Orient.landscape)!;
      expect(p.firstWhere((i) => i.id == 'b').row, 1);
    });

    test('add reports full grid and unique ids', () {
      final next = addButton([a], btn('btn-1', 0, 0), Orient.portrait)!;
      expect(next.length, 2);
      expect(newButtonId(next), 'btn-2');
      final full = [
        for (var i = 0; i < kMaxItems; i++) btn('x$i', i % 3, i ~/ 3),
      ];
      expect(addButton(full, btn('n', 0, 0), Orient.portrait), isNull);
    });

    test('normalize puts every button in deck columns', () {
      final wide = [
        GridItem(id: 'w', type: typeMute, col: 4, row: 0, colSpan: 2, rowSpan: 2),
      ];
      final r = normalizeDeck(wide, Orient.portrait);
      expect(r.single.colSpan, 1);
      expect(r.single.col, lessThan(3));
    });
  });

  group('controller', () {
    test('edit mode remove and reorder persists', () async {
      await seed(landscape: [
        btn('a', 0, 0, actionId: '1'),
        btn('b', 1, 0, actionId: '2'),
        btn('c', 2, 0, actionId: '3'),
      ], portrait: [
        btn('p', 0, 0, actionId: '9'),
      ]);
      final c = ProviderContainer();
      addTearDown(c.dispose);
      await ctl(c).ensureLoaded(Orient.landscape);
      await ctl(c).move(Orient.landscape, 'a', 4, 0);
      await ctl(c).remove(Orient.landscape, 'b');
      final store = LayoutStore();
      final saved = await store.load(Orient.landscape, screenDeck);
      expect(saved.map((i) => i.id).toSet(), {'a', 'c'});
      expect(saved.firstWhere((i) => i.id == 'a').col, 4);
      final other = await store.load(Orient.portrait, screenDeck);
      expect(other.single.id, 'p');
    });

    test('bind keeps position and stores action id only in config', () async {
      await seed(landscape: [btn('m', 2, 1, type: typeMute)]);
      final c = ProviderContainer();
      addTearDown(c.dispose);
      await ctl(c).ensureLoaded(Orient.landscape);
      await ctl(c).bind(Orient.landscape, 'm', 'srv-7');
      final i = c.read(deckControllerProvider).of(Orient.landscape)!.single;
      expect((i.col, i.row), (2, 1));
      expect(DeckButton.of(i).actionId, 'srv-7');
    });
  });

  group('widgets', () {
    testWidgets('long press drag moves a button and persists', (tester) async {
      await seed(landscape: [
        btn('a', 0, 0, actionId: '1', label: 'Alfa'),
        btn('b', 1, 0, actionId: '2', label: 'Beta'),
      ]);
      final c = await pumpDeck(tester, FakeDeckApi());
      await tester.tap(find.text('Editar'));
      await settle(tester);
      final a0 = tester.getTopLeft(button('Alfa'));
      final stride = tester.getTopLeft(button('Beta')).dx - a0.dx;
      final g = await tester.startGesture(tester.getCenter(button('Alfa')));
      await tester.pump(kLongPressTimeout + const Duration(milliseconds: 50));
      await g.moveBy(Offset(stride * 2, 0));
      await tester.pump();
      await g.up();
      await settle(tester);
      final items = c.read(deckControllerProvider).of(Orient.landscape)!;
      expect(items.firstWhere((i) => i.id == 'a').col, 2);
      final saved = await LayoutStore().load(Orient.landscape, screenDeck);
      expect(saved.firstWhere((i) => i.id == 'a').col, 2);
    });

    testWidgets('remove button in edit mode', (tester) async {
      await seed(landscape: [
        btn('a', 0, 0, actionId: '1', label: 'Alfa'),
        btn('b', 1, 0, actionId: '2', label: 'Beta'),
      ]);
      await pumpDeck(tester, FakeDeckApi());
      await tester.tap(find.text('Editar'));
      await settle(tester);
      await tester.tap(find.byTooltip('Remover botão').first);
      await settle(tester);
      expect(find.text('Alfa'), findsNothing);
      expect(find.text('Beta'), findsOneWidget);
      final saved = await LayoutStore().load(Orient.landscape, screenDeck);
      expect(saved.map((i) => i.id), ['b']);
    });

    testWidgets('rotation during edit keeps both layouts', (tester) async {
      await seed(landscape: [
        btn('a', 0, 0, actionId: '1', label: 'Alfa'),
        btn('b', 1, 0, actionId: '2', label: 'Beta'),
      ], portrait: [
        btn('c', 0, 0, actionId: '3', label: 'Gama'),
        btn('d', 1, 0, actionId: '4', label: 'Delta'),
      ]);
      final prefs = await SharedPreferences.getInstance();
      final before = prefs.getString(layoutKey(Orient.landscape, screenDeck));
      final c = await pumpDeck(tester, FakeDeckApi());
      await tester.tap(find.text('Editar'));
      await settle(tester);

      setSize(tester, portraitSize);
      await settle(tester);
      expect(c.read(deckControllerProvider).editing, isTrue);
      expect(find.text('Gama'), findsOneWidget);
      await tester.tap(find.byTooltip('Remover botão').first);
      await settle(tester);

      setSize(tester, landscapeSize);
      await settle(tester);
      expect(find.text('Alfa'), findsOneWidget);
      expect(find.text('Beta'), findsOneWidget);
      expect(c.read(deckControllerProvider).editing, isTrue);
      expect(prefs.getString(layoutKey(Orient.landscape, screenDeck)), before);
      final portrait = await LayoutStore().load(Orient.portrait, screenDeck);
      expect(portrait.map((i) => i.id), ['d']);
    });
  });

  group('catalog', () {
    test('catalog search server-side and paginated', () async {
      final api = FakeDeckApi()
        ..catalogItems = [
          for (var i = 0; i < 120; i++) cat('app$i', 'App ${i.toString().padLeft(3, '0')}'),
        ];
      final p = CatalogPager(api, kinds: {'app'});
      await p.search('');
      expect(p.items.length, 50);
      await p.loadMore();
      await p.loadMore();
      expect(p.items.length, 120);
      expect(p.hasMore, isFalse);
      await p.loadMore(); // sem mais páginas: nenhum pedido
      expect(api.catalogCalls.map((c) => c.offset), [0, 50, 100]);
      await p.search('App 01');
      expect(api.catalogCalls.last.q, 'App 01');
      expect(api.catalogCalls.last.offset, 0);
      expect(p.items.length, 10);
    });

    test('pages without the wanted kind advance on their own', () async {
      final api = FakeDeckApi()
        ..catalogItems = [
          for (var i = 0; i < 60; i++) cat('m$i', 'A$i', kind: 'media'),
          cat('app1', 'Zeta'),
        ];
      final p = CatalogPager(api, kinds: {'app'});
      await p.search('');
      expect(p.items.map((i) => i.item), ['app1']);
      expect(api.catalogCalls.length, 2);
    });

    testWidgets('picker searches on the server and creates the button',
        (tester) async {
      await seed(landscape: <GridItem>[]);
      final api = FakeDeckApi()
        ..catalogItems = [cat('app-ff', 'Firefox'), cat('app-st', 'Steam')];
      final c = await pumpDeck(tester, api);
      await tester.tap(find.text('Editar'));
      await settle(tester);
      await tester.tap(find.byTooltip('Adicionar botão'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Abrir aplicativo'));
      await tester.pumpAndSettle();
      expect(api.catalogCalls.last, (q: null, offset: 0, limit: 50));
      await tester.enterText(find.byType(TextField), 'fire');
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pumpAndSettle();
      expect(api.catalogCalls.last.q, 'fire');
      expect(find.text('Steam'), findsNothing);
      await tester.tap(find.text('Firefox'));
      await tester.pumpAndSettle();
      expect(api.creates, ['app-ff']);
      final items = c.read(deckControllerProvider).of(Orient.landscape)!;
      expect(DeckButton.of(items.single).label, 'Firefox');
      expect(DeckButton.of(items.single).actionId, 'new-1');
    });
  });

  group('exec visibility', () {
    Future<void> openPicker(WidgetTester tester, FakeDeckApi api) async {
      await seed(landscape: <GridItem>[]);
      await pumpDeck(tester, api);
      await tester.tap(find.text('Editar'));
      await settle(tester);
      await tester.tap(find.byTooltip('Adicionar botão'));
      await tester.pumpAndSettle();
    }

    testWidgets('exec hidden when execAllowed false', (tester) async {
      await openPicker(tester, FakeDeckApi());
      await tester.drag(find.byType(ListView), const Offset(0, -600));
      await tester.pumpAndSettle();
      expect(find.text('Atalho de teclado'), findsOneWidget);
      expect(find.text('Executar comando', skipOffstage: false), findsNothing);
    });

    testWidgets('exec shown when the server lists it', (tester) async {
      final api = FakeDeckApi()
        ..catalogItems = [cat('exec', 'Comando livre', kind: 'exec')];
      await openPicker(tester, api);
      await tester.drag(find.byType(ListView), const Offset(0, -600));
      await tester.pumpAndSettle();
      expect(find.text('Executar comando'), findsOneWidget);
    });
  });

  group('forms', () {
    Future<void> openForm(WidgetTester tester, FakeDeckApi api, String cat) async {
      await seed(landscape: <GridItem>[]);
      await pumpDeck(tester, api);
      await tester.tap(find.text('Editar'));
      await settle(tester);
      await tester.tap(find.byTooltip('Adicionar botão'));
      await tester.pumpAndSettle();
      // A lista rola: a categoria pode estar fora da área visível.
      await tester.scrollUntilVisible(
        find.text(cat),
        100,
        scrollable: find.byType(Scrollable).last,
      );
      await tester.tap(find.text(cat));
      await tester.pumpAndSettle();
    }

    testWidgets('url form validates, says approval is needed, shows waiting',
        (tester) async {
      final api = FakeDeckApi()
        ..onCreate = (_, _) => const CreatePending('p1');
      await openForm(tester, api, 'Abrir URL');
      expect(find.textContaining('exigirá aprovação no PC'), findsOneWidget);
      await tester.enterText(find.byType(TextField).first, 'ftp://x');
      await tester.ensureVisible(find.text('Criar botão'));
      await tester.tap(find.text('Criar botão'));
      await tester.pumpAndSettle();
      expect(find.textContaining('http://'), findsOneWidget);
      expect(api.creates, isEmpty);
      await tester.enterText(find.byType(TextField).first, 'https://youtube.com');
      await tester.ensureVisible(find.text('Criar botão'));
      await tester.tap(find.text('Criar botão'));
      await tester.pumpAndSettle();
      expect(api.creates, ['url']);
      expect(find.text('aguardando aprovação no PC'), findsWidgets);
    });

    testWidgets('URL gets https and can pick the browser', (tester) async {
      final api = FakeDeckApi()
        ..onCreate = ((_, _) => const CreatePending('p1'))
        ..catalogItems = [
          cat('browser:firefox', 'Firefox', kind: 'browser'),
        ];
      await openForm(tester, api, 'Abrir URL');
      await tester.enterText(
        find.byType(TextField).first,
        'YouTube.com/watch?v=AbC',
      );
      await tester.tap(find.text('Padrão do PC'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Firefox').last);
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Criar botão'));
      await tester.tap(find.text('Criar botão'));
      await tester.pumpAndSettle();
      expect(api.createParams.single, {
        'url': 'https://youtube.com/watch?v=AbC',
        'name': 'youtube.com',
        'browser': 'firefox',
      });
    });

    testWidgets('action limit error is shown in Portuguese', (tester) async {
      final api = FakeDeckApi()
        ..onCreate = (_, _) => CreateFailed(
            createErrorText('limite de ações do aparelho atingido'));
      await openForm(tester, api, 'Atalho de teclado');
      await tester.enterText(find.byType(TextField).first, 'ctrl+shift+m');
      await tester.ensureVisible(find.text('Criar botão'));
      await tester.tap(find.text('Criar botão'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Limite de botões atingido'), findsOneWidget);
    });
  });
}
