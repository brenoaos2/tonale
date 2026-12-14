import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:painel_pc/app_shell.dart';
import 'package:painel_pc/features/deck/deck_api.dart';
import 'package:painel_pc/features/deck/deck_constants.dart';
import 'package:painel_pc/features/deck/deck_page.dart';
import 'package:painel_pc/layout/layout_model.dart';
import 'package:painel_pc/layout/layout_store.dart';
import 'package:painel_pc/protocol/messages.dart';
import 'package:shared_preferences/shared_preferences.dart';

typedef RunCall = ({String id, String? arg, bool force});
typedef CatalogCall = ({String? q, int? offset, int? limit});

/// Rede falsa do deck: registra chamadas e deixa o teste empurrar estados.
class FakeDeckApi implements DeckApi {
  final calls = <String>[];
  final runs = <RunCall>[];
  final catalogCalls = <CatalogCall>[];
  final creates = <String>[];
  final _states = StreamController<StatesMsg>.broadcast();
  var _n = 0;

  List<CatalogItem> catalogItems = [];
  final icons = <String, Uint8List>{};
  final iconCalls = <String>[];
  final createParams = <Map<String, String>?>[];
  Future<RunRes> Function(RunCall call) onRun =
      (c) async => RunRes(id: c.id, ok: true);
  CreateResult Function(String item, Map<String, String>? params)? onCreate;

  @override
  Stream<StatesMsg> get states => _states.stream;

  @override
  Future<void> subscribe() async => calls.add('sub:deck');

  @override
  Future<void> unsubscribe() async => calls.add('unsub:deck');

  @override
  Future<CatalogMsg> catalog({String? q, int? offset, int? limit}) async {
    catalogCalls.add((q: q, offset: offset, limit: limit));
    final nq = (q ?? '').toLowerCase();
    final hit = [
      for (final i in catalogItems)
        if (nq.isEmpty || i.label.toLowerCase().contains(nq)) i,
    ];
    final o = offset ?? 0;
    final page = hit.skip(o).take(limit ?? 50).toList();
    return CatalogMsg(items: page, total: hit.length, offset: o);
  }

  @override
  Future<CreateResult> create(String item, Map<String, String>? params) async {
    creates.add(item);
    createParams.add(params);
    return onCreate?.call(item, params) ?? CreateOk('new-${++_n}');
  }

  @override
  Future<Uint8List?> icon(String id) async {
    iconCalls.add(id);
    return icons[id];
  }

  @override
  Future<RunRes> run(String id, {String? arg, bool force = false}) {
    final c = (id: id, arg: arg, force: force);
    runs.add(c);
    return onRun(c);
  }

  void push(Map<String, DeckState> map, {bool full = false}) =>
      _states.add(StatesMsg(full: full, map: map));
}

CatalogItem cat(String item, String label,
        {String kind = 'app', bool available = true}) =>
    CatalogItem(
        item: item, label: label, kind: kind, icon: 'apps', available: available);

const DeckState idle = DeckState(active: false, approval: Approval.ok);
const DeckState active = DeckState(
  active: true,
  approval: Approval.ok,
  front: true,
);
const DeckState background = DeckState(active: true, approval: Approval.ok);

GridItem btn(String id, int col, int row,
        {String? actionId,
        String kind = 'app',
        String label = 'Botão',
        String type = typeDeckAction}) =>
    GridItem(
      id: id,
      type: type,
      col: col,
      row: row,
      config: {
        cfgActionId: ?actionId,
        cfgKind: kind,
        cfgLabel: label,
        cfgIcon: 'apps',
      },
    );

Future<void> seed({List<GridItem>? landscape, List<GridItem>? portrait}) async {
  String enc(List<GridItem> l) => jsonEncode([for (final i in l) i.toJson()]);
  SharedPreferences.setMockInitialValues({
    if (landscape != null) layoutKey(Orient.landscape, screenDeck): enc(landscape),
    if (portrait != null) layoutKey(Orient.portrait, screenDeck): enc(portrait),
  });
}

void setSize(WidgetTester t, Size s) {
  t.view.physicalSize = s;
  t.view.devicePixelRatio = 1;
  addTearDown(t.view.reset);
}

const Size landscapeSize = Size(822, 411);
const Size portraitSize = Size(411, 822);

Future<ProviderContainer> pumpDeck(
  WidgetTester tester,
  FakeDeckApi api, {
  Size size = landscapeSize,
  bool visible = true,
}) async {
  setSize(tester, size);
  final container = ProviderContainer(
    overrides: [deckApiProvider.overrideWithValue(api)],
  );
  addTearDown(container.dispose);
  if (visible) container.read(activeTabProvider.notifier).select(tabDeck);
  await tester.pumpWidget(UncontrolledProviderScope(
    container: container,
    child: const MaterialApp(home: Scaffold(body: DeckPage())),
  ));
  await tester.pump();
  await tester.pump();
  return container;
}

Finder button(String label) => find.widgetWithText(InkWell, label);

extension WithStep on GridItem {
  GridItem withStep(int step) => GridItem(
        id: id,
        type: type,
        col: col,
        row: row,
        config: {...config, cfgStep: step},
      );
}
