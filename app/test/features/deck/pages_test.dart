import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/app_shell.dart';
import 'package:painel_pc/connection/connection.dart';
import 'package:painel_pc/features/deck/deck_api.dart';
import 'package:painel_pc/features/deck/deck_controller.dart';
import 'package:painel_pc/features/deck/deck_page.dart';
import 'package:painel_pc/layout/layout_model.dart';
import 'package:painel_pc/layout/layout_store.dart';

import 'fakes.dart';

/// Espera o carrossel parar: enquanto desliza, ele ignora toques.
Future<void> _settle(WidgetTester t) => t.pumpAndSettle();

Future<ProviderContainer> _pumpShell(WidgetTester tester) async {
  setSize(tester, landscapeSize);
  final container = ProviderContainer(
    overrides: [
      deckApiProvider.overrideWithValue(FakeDeckApi()),
      // Pareado: senão o convite de pareamento cobre as telas.
      pairedProvider.overrideWith((ref) async => true),
      connStatusProvider.overrideWithValue(ConnState.online),
    ],
  );
  addTearDown(container.dispose);
  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: MaterialApp(
        home: AppShell(
          tabs: [
            placeholderTab(tabDashboard, 'Painel', Icons.dashboard),
            deckTab,
            placeholderTab(tabSettings, 'Ajustes', Icons.settings),
          ],
        ),
      ),
    ),
  );
  await _settle(tester);
  return container;
}

Future<void> _swipe(WidgetTester t, double dx) async {
  await t.flingFrom(const Offset(400, 250), Offset(dx, 0), 1500);
  await _settle(t);
}

void main() {
  testWidgets('swiping goes dashboard, deck pages, settings', (tester) async {
    await seed();
    final c = await _pumpShell(tester);
    await c.read(deckControllerProvider.notifier).addPage();
    await _settle(tester);
    final seen = <(String, int)>[];
    for (var i = 0; i < 4; i++) {
      seen.add((c.read(activeTabProvider), c.read(activeSubPageProvider)));
      await _swipe(tester, -400);
    }
    expect(seen, [
      (tabDashboard, 0),
      (tabDeck, 0),
      (tabDeck, 1),
      (tabSettings, 0),
    ]);
    await _swipe(tester, 400);
    expect(c.read(activeSubPageProvider), 1);
  });

  testWidgets('new page opens empty, locks swiping and can be deleted', (
    tester,
  ) async {
    await seed();
    final c = await _pumpShell(tester);
    await _swipe(tester, -400);
    await tester.tap(find.text('Editar'));
    await _settle(tester);
    await tester.tap(find.byTooltip('Nova página'));
    await _settle(tester);
    expect(c.read(activeSubPageProvider), 1);
    expect(find.text('Editando: Página 2 de 2'), findsOneWidget);
    expect(c.read(deckControllerProvider).of(Orient.landscape, 'deck.p2'), []);

    await _swipe(tester, -400);
    expect(c.read(activeTabProvider), tabDeck, reason: 'editando não desliza');
    expect(c.read(activeSubPageProvider), 1, reason: 'editando não desliza');

    await tester.tap(find.byTooltip('Excluir página'));
    await _settle(tester);
    await tester.tap(find.text('Excluir'));
    await _settle(tester);
    expect(c.read(deckControllerProvider).pages, ['deck']);
    expect(c.read(activeSubPageProvider), 0);
    expect(await LayoutStore().loadDeckPages(), ['deck']);
  });

  testWidgets('renomear a página pelo título, e excluir esquece o nome', (
    tester,
  ) async {
    await seed();
    final c = await _pumpShell(tester);
    await _swipe(tester, -400);
    await tester.tap(find.text('Editar'));
    await _settle(tester);
    await tester.tap(find.byTooltip('Nova página'));
    await _settle(tester);
    await tester.tap(find.byTooltip('Renomear página'));
    await _settle(tester);
    await tester.enterText(find.byType(TextField), '  Trabalho ');
    await tester.tap(find.text('Salvar'));
    await _settle(tester);
    expect(find.text('Editando: Trabalho · 2 de 2'), findsOneWidget);
    expect(await LayoutStore().loadDeckNames(), {'deck.p2': 'Trabalho'});

    await tester.tap(find.byTooltip('Excluir página'));
    await _settle(tester);
    await tester.tap(find.text('Excluir'));
    await _settle(tester);
    expect(await LayoutStore().loadDeckNames(), isEmpty);
    expect(c.read(deckControllerProvider).names, isEmpty);
  });

  testWidgets('pages can be reordered and the order is kept', (tester) async {
    await seed();
    final c = await _pumpShell(tester);
    await _swipe(tester, -400);
    await tester.tap(find.text('Editar'));
    await _settle(tester);
    await tester.tap(find.byTooltip('Nova página'));
    await _settle(tester);
    await tester.tap(find.byTooltip('Mover página para antes'));
    await _settle(tester);
    expect(c.read(deckControllerProvider).pages, ['deck.p2', 'deck']);
    expect(c.read(activeSubPageProvider), 0);
    expect(await LayoutStore().loadDeckPages(), ['deck.p2', 'deck']);
  });

  test('page list survives bad data and keeps the first page', () async {
    await seed();
    final store = LayoutStore();
    await store.saveDeckPages(['deck.p3', 'lixo', 'dashboard']);
    expect(await store.loadDeckPages(), ['deck', 'deck.p3']);
  });
}
