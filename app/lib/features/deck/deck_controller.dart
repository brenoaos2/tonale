import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../layout/layout_model.dart';
import '../../layout/layout_store.dart';
import '../../protocol/messages.dart';
import 'deck_api.dart';
import 'deck_constants.dart';
import 'deck_model.dart';
import 'deck_state.dart';

final deckLayoutStoreProvider = Provider<LayoutStore>((_) => LayoutStore());

/// Layouts do deck por página e orientação (ausente = não carregado), as
/// páginas existentes e o modo edição.
class DeckLayoutState {
  const DeckLayoutState({
    this.layouts = const {},
    this.pages = const [screenDeck],
    this.editing = false,
    this.names = const {},
  });

  final Map<(String, Orient), List<GridItem>> layouts;
  final List<String> pages;
  final bool editing;

  /// Nomes das páginas renomeadas (id -> nome).
  final Map<String, String> names;

  List<GridItem>? of(Orient o, [String page = screenDeck]) =>
      layouts[(page, o)];

  /// Botões de todas as páginas já carregadas na orientação.
  List<GridItem> all(Orient o) => [for (final p in pages) ...?of(o, p)];

  /// Página onde está o botão [id].
  String? pageOf(Orient o, String id) {
    for (final p in pages) {
      if (of(o, p)?.any((i) => i.id == id) ?? false) return p;
    }
    return null;
  }

  DeckLayoutState copy({
    Map<(String, Orient), List<GridItem>>? layouts,
    List<String>? pages,
    bool? editing,
    Map<String, String>? names,
  }) => DeckLayoutState(
    layouts: layouts ?? this.layouts,
    pages: pages ?? this.pages,
    editing: editing ?? this.editing,
    names: names ?? this.names,
  );
}

/// Carrega, edita e persiste os botões, sempre por orientação: salvar numa
/// orientação nunca toca a outra.
class DeckController extends Notifier<DeckLayoutState> {
  final Set<(String, Orient)> _loading = {};

  @override
  DeckLayoutState build() {
    unawaited(_loadPages());
    return const DeckLayoutState();
  }

  LayoutStore get _store => ref.read(deckLayoutStoreProvider);

  Future<void> _loadPages() async {
    final pages = await _store.loadDeckPages();
    final names = await _store.loadDeckNames();
    state = state.copy(pages: pages, names: names);
  }

  Future<void> ensureLoaded(Orient o, [String page = screenDeck]) async {
    final key = (page, o);
    if (state.layouts[key] != null || !_loading.add(key)) return;
    try {
      final raw = await _store.load(o, page);
      if (state.layouts[key] == null) _put(key, normalizeDeck(raw, o));
    } finally {
      _loading.remove(key);
    }
  }

  void _put((String, Orient) key, List<GridItem> items) =>
      state = state.copy(layouts: {...state.layouts, key: items});

  void startEditing() => state = state.copy(editing: true);
  void finishEditing() => state = state.copy(editing: false);

  /// Cria uma página vazia no fim e devolve a posição dela.
  Future<int> addPage() async {
    var n = 2;
    while (state.pages.contains('$screenDeck.p$n')) {
      n++;
    }
    final pages = [...state.pages, '$screenDeck.p$n'];
    state = state.copy(pages: pages);
    await _store.saveDeckPages(pages);
    return pages.length - 1;
  }

  /// Dá nome à página; vazio volta a mostrar só o número.
  Future<void> renamePage(String page, String name) async {
    if (!state.pages.contains(page)) return;
    final names = {...state.names};
    final clean = name.trim();
    clean.isEmpty ? names.remove(page) : names[page] = clean;
    state = state.copy(names: names);
    await _store.saveDeckNames(names);
  }

  /// Apaga a página e os botões dela; a primeira nunca é apagada.
  Future<void> removePage(String page) async {
    if (page == screenDeck || !state.pages.contains(page)) return;
    state = state.copy(
      pages: [...state.pages]..remove(page),
      layouts: {...state.layouts}..removeWhere((k, _) => k.$1 == page),
      // O ID é reaproveitado: sem isto a página nova herdaria o nome.
      names: {...state.names}..remove(page),
    );
    await _store.saveDeckNames(state.names);
    await _store.saveDeckPages(state.pages);
    await _store.delete(page);
  }

  /// Troca a página de lugar ([delta] -1 ou 1); devolve a nova posição.
  Future<int> movePage(String page, int delta) async {
    final at = state.pages.indexOf(page);
    final to = at + delta;
    if (at < 0 || to < 0 || to >= state.pages.length) return at;
    final pages = [...state.pages]
      ..removeAt(at)
      ..insert(to, page);
    state = state.copy(pages: pages);
    await _store.saveDeckPages(pages);
    return to;
  }

  Future<void> move(Orient o, String id, int col, int row) =>
      _edit(o, id, (l) => moveButton(l, id, col, row, o));

  Future<void> remove(Orient o, String id) => _edit(
    o,
    id,
    (l) => [
      for (final i in l)
        if (i.id != id) i,
    ],
  );

  Future<void> bind(Orient o, String id, String actionId) =>
      _edit(o, id, (l) => bindAction(l, id, actionId));

  /// Acrescenta na [page]; devolve falso se a grade estiver cheia.
  Future<bool> add(Orient o, GridItem item, [String page = screenDeck]) async {
    final cur = state.of(o, page);
    final next = cur == null ? null : addButton(cur, item, o);
    if (next == null) return false;
    await _commit((page, o), next);
    return true;
  }

  Future<void> _edit(
    Orient o,
    String id,
    List<GridItem>? Function(List<GridItem>) f,
  ) async {
    final page = state.pageOf(o, id);
    if (page == null) return;
    final next = f(state.of(o, page)!);
    if (next != null) await _commit((page, o), next);
  }

  Future<void> _commit((String, Orient) key, List<GridItem> next) async {
    _put(key, next);
    await _store.save(key.$2, key.$1, next);
  }
}

final deckControllerProvider =
    NotifierProvider<DeckController, DeckLayoutState>(DeckController.new);

// -------------------------------------------------------------- execução

enum PressOutcome { done, offerForce }

/// Executa botões: cria a ação no primeiro toque dos botões de fábrica, envia
/// só o id (mais `arg` de volume) e traduz o resultado em avisos.
class DeckRunner {
  DeckRunner(this._ref);
  final Ref _ref;
  final Set<String> _bindTried = {};

  DeckApi get _api => _ref.read(deckApiProvider);
  DeckFeed get _feed => _ref.read(deckFeedProvider.notifier);
  DeckView get _view => _ref.read(deckFeedProvider);
  DeckController get _layout => _ref.read(deckControllerProvider.notifier);

  Future<PressOutcome> press(Orient o, GridItem g) async {
    final b = DeckButton.of(g);
    if (_view.busy.contains(b.id)) return PressOutcome.done;
    _feed.setBusy(b.id, true);
    try {
      return await _press(o, b);
    } finally {
      _feed.setBusy(b.id, false);
    }
  }

  Future<PressOutcome> _press(Orient o, DeckButton b) async {
    _feed.notice(b.id, null);
    final id = b.actionId ?? await _bind(o, b);
    if (id == null || !_runnable(id)) return PressOutcome.done;
    unawaited(_buzz());
    _react(b, id);
    return _run(b, id);
  }

  /// Resposta visual na hora; quem tem estado espera o PC confirmar.
  void _react(DeckButton b, String id) {
    final next = predictPress(b.kind, _view.stateOf(id));
    next == null ? _feed.flash(b.id) : _feed.expect(id, next);
  }

  bool _runnable(String id) => switch (_view.statusOf(id)) {
        BtnStatus.idle || BtnStatus.active => true,
        _ => false,
      };

  Future<void> _buzz() async {
    try {
      await HapticFeedback.lightImpact();
    } on Object {
      // Sem vibrador: ignora.
    }
  }

  Future<String?> _bind(Orient o, DeckButton b) async {
    final item = b.item;
    if (item == null) return null;
    final r = await _api.create(item, null);
    switch (r) {
      case CreateOk(:final id):
        await _layout.bind(o, b.id, id);
        return id;
      case CreatePending(:final id):
        _feed.markPending(id);
        await _layout.bind(o, b.id, id);
        return null;
      case CreateFailed(:final message):
        _feed.notice(b.id, message);
        return null;
    }
  }

  /// Liga os botões de fábrica ainda sem ação (uma tentativa por sessão).
  Future<void> bindUnbound(Orient o) async {
    final items = _ref.read(deckControllerProvider).of(o) ?? const [];
    for (final g in items) {
      final b = DeckButton.of(g);
      if (b.isBound || b.item == null || !_bindTried.add('${o.name}/${b.id}')) {
        continue;
      }
      await _bindBusy(o, b);
    }
  }

  /// Marca o botão ocupado: um toque durante a criação não cria outra ação.
  Future<void> _bindBusy(Orient o, DeckButton b) async {
    if (_view.busy.contains(b.id)) return;
    _feed.setBusy(b.id, true);
    try {
      await _bind(o, b);
    } finally {
      _feed.setBusy(b.id, false);
    }
  }

  /// Cria a ação do seletor e põe o botão na grade. Devolve uma mensagem
  /// para o usuário (erro ou aviso de aprovação) ou nulo se tudo certo.
  Future<String?> addPicked(
    Orient o,
    PickedAction p, [
    String page = screenDeck,
  ]) async {
    final items =
        _ref.read(deckControllerProvider).of(o, page) ?? const <GridItem>[];
    final probe = newDeckItem(
        id: 'probe', actionId: 'x', label: '', kind: p.kind, icon: p.icon);
    if (addButton(items, probe, o) == null) return DeckText.gridFull;
    final r = await _api.create(p.item, p.params);
    return switch (r) {
      CreateOk(:final id) => _place(o, p, id, page, pending: false),
      CreatePending(:final id) => _place(o, p, id, page, pending: true),
      CreateFailed(:final message) => Future.value(message),
    };
  }

  Future<String?> _place(
    Orient o,
    PickedAction p,
    String id,
    String page, {
    required bool pending,
  }) async {
    if (pending) _feed.markPending(id);
    final item = newDeckItem(
      // Único entre as páginas: avisos e "ocupado" são guardados por id.
      id: newButtonId(_ref.read(deckControllerProvider).all(o)),
      actionId: id,
      label: p.label,
      kind: p.kind,
      icon: p.icon,
      step: p.step,
    );
    final ok = await _layout.add(o, item, page);
    if (!ok) return DeckText.gridFull;
    return pending ? DeckText.createdPending : null;
  }

  /// Fecha o app do botão; [PressOutcome.offerForce] se ele não fechou.
  Future<PressOutcome> close(Orient o, GridItem g, {bool force = false}) async {
    final b = DeckButton.of(g);
    final id = b.actionId;
    if (id == null) return PressOutcome.done;
    return _run(b, id, force: force, closing: true);
  }

  Future<PressOutcome> _run(
    DeckButton b,
    String id, {
    bool force = false,
    bool closing = false,
  }) async {
    final offer = closing && !force;
    try {
      final arg = closing ? kCloseArg : _arg(b, id);
      final r = await _api.run(id, arg: arg, force: force);
      return _result(b, id, r, closing: offer);
    } on TimeoutException {
      _feed.forget(id);
      return _failure(b, DeckText.noAnswer, closing: offer);
    } on Object {
      _feed.forget(id);
      _feed.notice(b.id, DeckText.offline);
      return PressOutcome.done;
    }
  }

  PressOutcome _result(DeckButton b, String id, RunRes r, {required bool closing}) {
    if (r.ok) return PressOutcome.done;
    _feed.forget(id);
    switch (r.code) {
      case RunCode.pending:
        _feed.markPending(id);
      case RunCode.unavailable:
        _feed.notice(b.id, r.msg ?? DeckText.unavailable);
      case RunCode.denied:
        _feed.notice(b.id, DeckText.denied);
      default:
        return _failure(b, DeckText.failed, closing: closing);
    }
    return PressOutcome.done;
  }

  /// Fechar app que não fechou: oferece forçar; senão só avisa.
  PressOutcome _failure(DeckButton b, String text, {required bool closing}) {
    if (closing && b.kind == DeckKind.app) return PressOutcome.offerForce;
    _feed.notice(b.id, text);
    return PressOutcome.done;
  }

  /// Volume: valor absoluto 0-100 a partir do estado atual somado ao passo.
  String? _arg(DeckButton b, String id) {
    if (!b.isVolume) return null;
    final base = _feed.stateOf(id)?.value ?? 50;
    final v = (base + (b.step ?? kVolumeStep)).clamp(0, 100);
    return v.round().toString();
  }
}

final deckRunnerProvider = Provider<DeckRunner>(DeckRunner.new);
