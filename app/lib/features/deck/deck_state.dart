import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../app_shell.dart';
import '../../protocol/messages.dart';
import 'deck_api.dart';
import 'deck_constants.dart';

/// Como um botão aparece.
enum BtnStatus { idle, active, pending, rejected, unavailable, missing }

/// Visão do deck: estados vindos do servidor e avisos locais por botão.
class DeckView {
  const DeckView({
    this.states = const {},
    this.synced = false,
    this.notices = const {},
    this.localPending = const {},
    this.busy = const {},
    this.expected = const {},
    this.flashing = const {},
  });

  final Map<String, DeckState> states;

  /// Já chegou o `states{full}` desta assinatura.
  final bool synced;

  /// Aviso por id de botão (da grade).
  final Map<String, String> notices;

  /// Ações que sabemos pendentes (criadas ou executadas) até o `states` decidir.
  final Set<String> localPending;
  final Set<String> busy;

  /// Estado que o toque deve produzir, mostrado até o PC confirmar.
  final Map<String, DeckState> expected;

  /// Botões sem estado acesos por um instante após o toque.
  final Set<String> flashing;

  DeckState? stateOf(String actionId) => expected[actionId] ?? states[actionId];

  BtnStatus statusOf(String? actionId) {
    if (actionId == null) return BtnStatus.idle;
    final s = stateOf(actionId);
    if (s == null) return _withoutState(actionId);
    return switch (s.approval) {
      Approval.rejected => BtnStatus.rejected,
      Approval.pending => BtnStatus.pending,
      _ => _approved(s),
    };
  }

  BtnStatus _withoutState(String actionId) {
    if (localPending.contains(actionId)) return BtnStatus.pending;
    return synced ? BtnStatus.missing : BtnStatus.idle;
  }

  BtnStatus _approved(DeckState s) {
    if (s.unavailable) return BtnStatus.unavailable;
    return s.active ? BtnStatus.active : BtnStatus.idle;
  }

  DeckView copy({
    Map<String, DeckState>? states,
    bool? synced,
    Map<String, String>? notices,
    Set<String>? localPending,
    Set<String>? busy,
    Map<String, DeckState>? expected,
    Set<String>? flashing,
  }) =>
      DeckView(
        states: states ?? this.states,
        synced: synced ?? this.synced,
        notices: notices ?? this.notices,
        localPending: localPending ?? this.localPending,
        busy: busy ?? this.busy,
        expected: expected ?? this.expected,
        flashing: flashing ?? this.flashing,
      );
}

bool _same(DeckState a, DeckState b) =>
    a.active == b.active && a.front == b.front;

/// Assina `deck` só com a aba visível e o app em primeiro plano; `states{full}`
/// substitui o mapa e os deltas se somam a ele. Ao esconder a aba, cancela.
class DeckFeed extends Notifier<DeckView> {
  DeckView _view = const DeckView();
  final Map<String, Timer> _timers = {};

  @override
  DeckView build() {
    ref.onDispose(_dropTransients);
    // O primeiro plano é observado também direto: só o sinal da aba não
    // reavaliava ao voltar a ela depois de esconder (curto-circuito do &&).
    final foreground = ref.watch(appForegroundProvider);
    if (foreground && ref.watch(tabVisibleProvider(tabDeck))) _attach();
    return _view;
  }

  void _attach() {
    final api = ref.read(deckApiProvider);
    // Escuta antes de assinar para não perder o snapshot completo.
    final sub = api.states.listen(_onStates);
    unawaited(api.subscribe());
    ref.onDispose(() {
      unawaited(sub.cancel());
      unawaited(api.unsubscribe());
      _view = _view.copy(synced: false);
    });
  }

  void _dropTransients() {
    for (final t in _timers.values) {
      t.cancel();
    }
    _timers.clear();
    _view = _view.copy(expected: const {}, flashing: const {});
  }

  void _after(String key, Duration wait, void Function() run) {
    _timers[key]?.cancel();
    _timers[key] = Timer(wait, run);
  }

  /// Mostra já o estado esperado; cai se o PC não confirmar a tempo.
  void expect(String actionId, DeckState next) {
    _set(_view.copy(expected: {..._view.expected, actionId: next}));
    _after('e:$actionId', kConfirmTime, () => forget(actionId));
  }

  void forget(String actionId) {
    _timers.remove('e:$actionId')?.cancel();
    if (!_view.expected.containsKey(actionId)) return;
    _set(_view.copy(expected: {..._view.expected}..remove(actionId)));
  }

  void flash(String buttonId) {
    _set(_view.copy(flashing: {..._view.flashing, buttonId}));
    _after('f:$buttonId', kFlashTime, () {
      _set(_view.copy(flashing: {..._view.flashing}..remove(buttonId)));
    });
  }

  void _set(DeckView v) {
    _view = v;
    state = v;
  }

  void _onStates(StatesMsg m) {
    final merged = m.full ? {...m.map} : {..._view.states, ...m.map};
    final pend = {..._view.localPending}..removeAll(_decidedIds(m));
    _set(_view.copy(
      states: merged,
      synced: m.full || _view.synced,
      localPending: m.full ? <String>{} : pend,
    ));
    _confirm(m);
  }

  void _confirm(StatesMsg m) {
    for (final e in m.map.entries) {
      final want = _view.expected[e.key];
      if (want != null && _same(want, e.value)) forget(e.key);
    }
  }

  Set<String> _decidedIds(StatesMsg m) => {
        for (final e in m.map.entries)
          if (e.value.approval != Approval.pending) e.key,
      };

  void markPending(String actionId) =>
      _set(_view.copy(localPending: {..._view.localPending, actionId}));

  void notice(String buttonId, String? text) {
    final n = {..._view.notices};
    if (text == null) {
      n.remove(buttonId);
    } else {
      n[buttonId] = text;
    }
    _set(_view.copy(notices: n));
  }

  void setBusy(String buttonId, bool busy) {
    final b = {..._view.busy};
    busy ? b.add(buttonId) : b.remove(buttonId);
    _set(_view.copy(busy: b));
  }

  DeckState? stateOf(String actionId) => _view.states[actionId];
}

final deckFeedProvider = NotifierProvider<DeckFeed, DeckView>(DeckFeed.new);
