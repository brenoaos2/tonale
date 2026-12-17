import 'dart:convert';

import 'package:shared_preferences/shared_preferences.dart';

import 'layout_defaults.dart';
import 'layout_model.dart';
import 'layout_ops.dart';

String layoutKey(Orient o, String screen) => 'layout.v1.${o.name}.$screen';

/// Layouts por orientação e tela. Cada orientação é independente depois da
/// primeira carga, que copia da outra (ou usa o padrão se ambas vazias).
class LayoutStore {
  Future<List<GridItem>> load(Orient o, String screen) async {
    _checkScreen(screen);
    final prefs = await SharedPreferences.getInstance();
    final raw = prefs.getString(layoutKey(o, screen));
    if (raw != null) {
      return _decode(raw, colsFor(o)) ?? defaultLayout(o, screen);
    }
    final copied = _copyFromOther(prefs, o, screen);
    if (copied == null) return defaultLayout(o, screen);
    await _write(prefs, o, screen, copied);
    return copied;
  }

  Future<void> save(Orient o, String screen, List<GridItem> items) async {
    _checkScreen(screen);
    await _write(await SharedPreferences.getInstance(), o, screen, items);
  }

  static const _pagesKey = 'layout.v1.deck.pages';

  /// Ids das páginas do deck, na ordem escolhida; [screenDeck] sempre existe.
  Future<List<String>> loadDeckPages() async {
    final prefs = await SharedPreferences.getInstance();
    final saved = prefs.getStringList(_pagesKey) ?? const <String>[];
    final pages = saved.where(isDeckScreen).toSet().toList();
    return pages.contains(screenDeck) ? pages : [screenDeck, ...pages];
  }

  Future<void> saveDeckPages(List<String> pages) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setStringList(_pagesKey, pages);
  }

  static const _namesKey = 'layout.v1.deck.names';

  /// Nomes dados às páginas do deck (id -> nome); sem entrada = sem nome.
  Future<Map<String, String>> loadDeckNames() async {
    final prefs = await SharedPreferences.getInstance();
    try {
      final raw = jsonDecode(prefs.getString(_namesKey) ?? '{}');
      return {
        if (raw is Map)
          for (final e in raw.entries)
            if (e.value is String) '${e.key}': e.value as String,
      };
    } on FormatException {
      return {};
    }
  }

  Future<void> saveDeckNames(Map<String, String> names) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_namesKey, jsonEncode(names));
  }

  Future<void> delete(String screen) async {
    _checkScreen(screen);
    final prefs = await SharedPreferences.getInstance();
    for (final o in Orient.values) {
      await prefs.remove(layoutKey(o, screen));
    }
  }

  /// Só copia quando a outra orientação tem layout salvo pelo usuário; o
  /// padrão nunca é persistido, então cada orientação usa o seu.
  List<GridItem>? _copyFromOther(
    SharedPreferences prefs,
    Orient o,
    String screen,
  ) {
    final other = otherOrient(o);
    final raw = prefs.getString(layoutKey(other, screen));
    final theirs = raw == null ? null : _decode(raw, colsFor(other));
    return theirs == null ? null : reflow(theirs, colsFor(o));
  }

  Future<void> _write(
    SharedPreferences prefs,
    Orient o,
    String screen,
    List<GridItem> items,
  ) => prefs.setString(
    layoutKey(o, screen),
    jsonEncode([for (final i in items) i.toJson()]),
  );
}

void _checkScreen(String screen) {
  if (screen != screenDashboard && !isDeckScreen(screen)) {
    throw ArgumentError.value(screen, 'screen', 'use dashboard ou deck');
  }
}

/// Null se o conteúdo estiver corrompido ou inconsistente com a grade.
List<GridItem>? _decode(String raw, int cols) {
  if (raw.length > kMaxLayoutJsonChars) return null;
  try {
    final list = jsonDecode(raw);
    if (list is! List || list.length > kMaxItems) return null;
    final items = [for (final j in list) GridItem.fromJson(j)];
    return isValidLayout(items, cols) ? items : null;
  } on FormatException {
    return null;
  }
}
