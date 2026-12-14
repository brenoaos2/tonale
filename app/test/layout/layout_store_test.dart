import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/layout/layout_defaults.dart';
import 'package:painel_pc/layout/layout_model.dart';
import 'package:painel_pc/layout/layout_ops.dart';
import 'package:painel_pc/layout/layout_store.dart';
import 'package:shared_preferences/shared_preferences.dart';

GridItem g(String id, int col, int row, [int cs = 1, int rs = 1]) =>
    GridItem(id: id, type: 't', col: col, row: row, colSpan: cs, rowSpan: rs);

void main() {
  setUp(() => SharedPreferences.setMockInitialValues({}));

  test('GridItem JSON round trip', () {
    const i = GridItem(
      id: 'a',
      type: 't',
      col: 1,
      row: 2,
      colSpan: 3,
      rowSpan: 2,
      config: {
        'k': [1, 2],
      },
    );
    expect(GridItem.fromJson(i.toJson()), i);
  });

  test('defaults on both empty', () async {
    final s = LayoutStore();
    final land = await s.load(Orient.landscape, screenDashboard);
    expect(land.map((i) => i.type), [
      typeGaugeCpu,
      typeGaugeGpu,
      typeRam,
      typeDisk,
      typeChartCpu,
      typeNet,
      typeCores,
      typeTop,
      typeWsl,
      typePower,
      typeTemp,
    ]);
    expect(isValidLayout(land, landscapeCols), isTrue);
    final deck = await LayoutStore().load(Orient.portrait, screenDeck);
    expect(deck.map((i) => i.type), [
      typeMute,
      typeVolDown,
      typeVolUp,
      typePlayPause,
      typeNext,
    ]);
    expect(isValidLayout(deck, portraitCols), isTrue);
  });

  test('first open copies from other orientation', () async {
    final s = LayoutStore();
    await s.save(Orient.landscape, screenDeck, [
      g('a', 8, 0, 2),
      g('b', 10, 0),
    ]);
    final p = await s.load(Orient.portrait, screenDeck);
    expect(p.map((i) => i.id).toSet(), {'a', 'b'});
    expect(isValidLayout(p, portraitCols), isTrue);
  });

  test('copy fits narrower grid without overlap or loss', () {
    final src = defaultLayout(Orient.landscape, screenDashboard);
    final out = reflow(src, portraitCols);
    expect(out.length, src.length);
    expect(out.map((i) => i.id).toSet(), src.map((i) => i.id).toSet());
    expect(isValidLayout(out, portraitCols), isTrue);
    expect(out.every((i) => i.colSpan <= portraitCols), isTrue);
    final wide = reflow([g('a', 0, 0, 12), g('b', 5, 0, 3)], 6);
    expect(isValidLayout(wide, 6), isTrue);
    expect(wide.first.colSpan, 6);
  });

  test('later edits do not touch other orientation', () async {
    final s = LayoutStore();
    await s.save(Orient.landscape, screenDeck, [g('a', 0, 0)]);
    await s.load(Orient.portrait, screenDeck);
    await s.save(Orient.landscape, screenDeck, [g('a', 3, 0), g('z', 5, 0)]);
    final p = await s.load(Orient.portrait, screenDeck);
    expect(p, [g('a', 0, 0)]);
  });

  test('save in A keeps B identical', () async {
    final s = LayoutStore();
    final b = [g('b1', 0, 0, 2), g('b2', 2, 0)];
    await s.save(Orient.portrait, screenDashboard, b);
    await s.save(Orient.landscape, screenDashboard, [g('x', 0, 0)]);
    expect(await s.load(Orient.portrait, screenDashboard), b);
  });

  test('corrupted stored layout falls back to defaults', () async {
    for (final bad in [
      '{{',
      '{"a":1}',
      '[{"id":"a"}]',
      '[{"id":"a","type":"t","col":5,"row":0,"colSpan":4,"rowSpan":1}]',
    ]) {
      SharedPreferences.setMockInitialValues({
        layoutKey(Orient.portrait, screenDeck): bad,
      });
      final p = await LayoutStore().load(Orient.portrait, screenDeck);
      expect(p, defaultLayout(Orient.portrait, screenDeck));
    }
  });

  test('defaults are per orientation in either open order', () async {
    final s = LayoutStore();
    final p = await s.load(Orient.portrait, screenDashboard);
    final l = await s.load(Orient.landscape, screenDashboard);
    expect(p, defaultLayout(Orient.portrait, screenDashboard));
    expect(l, defaultLayout(Orient.landscape, screenDashboard));
    expect(l.any((i) => i.col >= portraitCols), isTrue);
  });

  test('editing B does not touch A', () async {
    final s = LayoutStore();
    final a = [g('a', 0, 0)];
    await s.save(Orient.landscape, screenDeck, a);
    await s.save(Orient.portrait, screenDeck, [g('b', 1, 1)]);
    expect(await s.load(Orient.landscape, screenDeck), a);
  });

  test('limits are consistent between ops and decoder', () async {
    final tall = g('t', 0, kMaxRows - 2, 1, 2);
    expect(moveItem([tall], 't', 0, kMaxRows - 1, cols: 6), isNull);
    expect(
      resizeItem([g('a', 0, 0)], 'a', 1, 999999, cols: 6)!.single.rowSpan,
      kMaxRows,
    );
    await LayoutStore().save(Orient.portrait, screenDeck, [tall]);
    expect(await LayoutStore().load(Orient.portrait, screenDeck), [tall]);
  });

  test('duplicate ids: addItem renames, reflow dedupes and is idempotent', () {
    final added = addItem([g('a', 0, 0)], g('a', 0, 0), cols: 6);
    expect(added.map((i) => i.id), ['a', 'a-2']);
    final r = reflow([g('a', 0, 0, 2), g('a', 0, 0, 2), g('a', 1, 0)], 6);
    expect(r.map((i) => i.id).toSet().length, 3);
    expect(isValidLayout(r, 6), isTrue);
    expect(reflow(r, 6), r);
  });

  test('overlapping stored JSON falls back to defaults', () async {
    SharedPreferences.setMockInitialValues({
      layoutKey(Orient.portrait, screenDeck):
          '[{"id":"a","type":"t","col":0,"row":0,"colSpan":2,"rowSpan":1},'
          '{"id":"b","type":"t","col":1,"row":0,"colSpan":2,"rowSpan":1}]',
    });
    expect(
      await LayoutStore().load(Orient.portrait, screenDeck),
      defaultLayout(Orient.portrait, screenDeck),
    );
  });

  test('huge stored list falls back quickly', () async {
    final big =
        '[${List.filled(100000, '{"id":"a","type":"t","col":0,"row":0,'
        '"colSpan":1,"rowSpan":1}').join(',')}]';
    SharedPreferences.setMockInitialValues({
      layoutKey(Orient.portrait, screenDeck): big,
    });
    final sw = Stopwatch()..start();
    final r = await LayoutStore().load(Orient.portrait, screenDeck);
    expect(r, defaultLayout(Orient.portrait, screenDeck));
    expect(sw.elapsedMilliseconds, lessThan(1000));
    expect(isValidLayout(List.filled(100000, g('a', 0, 0)), 6), isFalse);
  });

  test('resizeItem outside grid throws', () {
    expect(
      () => resizeItem([g('a', 9, 0)], 'a', 1, 1, cols: 6),
      throwsArgumentError,
    );
  });

  test('config is immutable', () {
    final i = GridItem.fromJson({
      'id': 'a',
      'type': 't',
      'col': 0,
      'row': 0,
      'colSpan': 1,
      'rowSpan': 1,
      'config': {'k': 1},
    });
    expect(() => i.config['k'] = 2, throwsUnsupportedError);
  });

  test('rejects unknown screen', () {
    expect(() => LayoutStore().load(Orient.portrait, 'x'), throwsArgumentError);
  });

  group('moveItem', () {
    test('collision rejected', () {
      final items = [g('a', 0, 0, 2), g('b', 2, 0, 2)];
      expect(moveItem(items, 'b', 1, 0, cols: 12), isNull);
      expect(moveItem(items, 'b', 11, 0, cols: 12), isNull);
    });
    test('free move applies', () {
      final r = moveItem([g('a', 0, 0), g('b', 2, 0)], 'b', 5, 3, cols: 12)!;
      expect(r.last.col, 5);
      expect(r.last.row, 3);
    });
    test('pushes', () {
      final items = [g('a', 0, 0, 2), g('b', 2, 0, 2), g('c', 2, 1, 2)];
      final r = moveItem(items, 'a', 2, 0, cols: 12, push: true)!;
      expect(isValidLayout(r, 12), isTrue);
      expect(r.length, 3);
      expect(r.map((i) => i.id), ['a', 'b', 'c']);
      expect(r[0].row, 0);
      expect(r[1].row, 1);
      expect(r[2].row, 2);
    });
  });

  group('resize/add/remove', () {
    test('resizeItem clamps to grid', () {
      final r = resizeItem([g('a', 4, 0, 1)], 'a', 20, 0, cols: 6)!;
      expect(r.single.colSpan, 2);
      expect(r.single.rowSpan, 1);
    });
    test('resizeItem collision rejected', () {
      expect(
        resizeItem([g('a', 0, 0), g('b', 1, 0)], 'a', 2, 1, cols: 6),
        isNull,
      );
    });
    test('addItem finds free spot and removeItem removes', () {
      final items = [g('a', 0, 0, 6)];
      final r = addItem(items, g('n', 0, 0, 2), cols: 6);
      expect(isValidLayout(r, 6), isTrue);
      expect(r.last.row, 1);
      expect(removeItem(r, 'n'), items);
    });
  });
}
