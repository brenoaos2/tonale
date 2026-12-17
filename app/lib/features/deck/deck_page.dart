import 'dart:async';

import 'package:flutter/scheduler.dart' show SchedulerBinding;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../app_shell.dart';
import '../../layout/layout_model.dart';
import '../../protocol/messages.dart';
import 'action_picker.dart';
import 'deck_constants.dart';
import 'deck_controller.dart';
import 'deck_grid.dart';
import 'deck_icons.dart';
import 'deck_model.dart';
import 'deck_state.dart';

/// Aba do deck para o [AppShell].
final AppTab deckTab = AppTab(
  id: tabDeck,
  label: 'Deck',
  icon: Icons.grid_view,
  builder: (_) => const DeckPage(),
  pages: (ref) => ref.watch(deckControllerProvider.select((s) => s.pages)),
  pageBuilder: (page) => DeckPage(key: ValueKey(page), page: page),
  locked: (ref) => ref.watch(deckControllerProvider.select((s) => s.editing)),
);

Orient _orientOf(BuildContext context) =>
    isLandscape(context) ? Orient.landscape : Orient.portrait;

bool _hasIcon(String kind) =>
    kind == DeckKind.app || kind == DeckKind.appVolume || kind == DeckKind.url;

class DeckPage extends ConsumerStatefulWidget {
  const DeckPage({super.key, this.page = screenDeck});

  /// Id da página do deck.
  final String page;

  @override
  ConsumerState<DeckPage> createState() => _DeckPageState();
}

class _DeckPageState extends ConsumerState<DeckPage> {
  /// Pede o layout que ainda falta.
  void _loadSoon(Orient o) {
    SchedulerBinding.instance.addPostFrameCallback((_) {
      if (mounted) unawaited(_ctl.ensureLoaded(o, widget.page));
    });
  }

  DeckController get _ctl => ref.read(deckControllerProvider.notifier);
  DeckRunner get _runner => ref.read(deckRunnerProvider);

  void _toast(String text) {
    if (!mounted) return;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(text)));
  }

  /// Desligar e reiniciar pedem confirmação a cada toque.
  Future<void> _tap(Orient o, GridItem g) async {
    final b = DeckButton.of(g);
    if (b.kind == DeckKind.power) {
      final ok = await _confirm(
        '${b.label}?',
        b.icon == 'wsl'
            ? 'Tudo que roda no WSL será encerrado, inclusive o Docker. O que '
                  'não estiver salvo se perde.'
            : 'Trabalho não salvo pode impedir o desligamento.',
        'Confirmar',
      );
      if (!ok || !mounted) return;
    }
    await _runner.press(o, g);
  }

  /// Segurar um app aberto fecha (com confirmação).
  Future<void> _hold(Orient o, GridItem g) async {
    final b = DeckButton.of(g);
    final status = ref.read(deckFeedProvider).statusOf(b.actionId);
    if (b.kind != DeckKind.app || status != BtnStatus.active) return;
    final ok = await _confirm(
      'Fechar ${b.label}?',
      'O app será fechado no PC.',
      'Fechar',
    );
    if (!ok || !mounted) return;
    final out = await _runner.close(o, g);
    if (out != PressOutcome.offerForce || !mounted) return;
    final force = await _confirm(
      'Forçar fechamento?',
      'O app não fechou normalmente. Forçar o fechamento pode perder '
          'dados não salvos.',
      'Forçar fechamento',
    );
    if (force) await _runner.close(o, g, force: true);
  }

  Future<bool> _confirm(String title, String text, String action) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(title),
        content: Text(text),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('Cancelar'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(ctx).pop(true),
            child: Text(action),
          ),
        ],
      ),
    );
    return ok ?? false;
  }

  Future<void> _add(Orient o) async {
    final picked = await showActionPicker(context);
    if (picked == null || !mounted) return;
    final msg = await _runner.addPicked(o, picked, widget.page);
    if (msg != null) _toast(msg);
  }

  Future<void> _addPage() async {
    final sub = ref.read(activeSubPageProvider.notifier);
    sub.select(await _ctl.addPage());
  }

  Future<void> _movePage(int delta) async {
    final sub = ref.read(activeSubPageProvider.notifier);
    sub.select(await _ctl.movePage(widget.page, delta));
  }

  Widget _pageButton(IconData icon, String tip, VoidCallback onPressed) =>
      IconButton(
        tooltip: tip,
        iconSize: 28,
        constraints: const BoxConstraints(
          minWidth: kDeckMinTouch,
          minHeight: kDeckMinTouch,
        ),
        onPressed: onPressed,
        icon: Icon(icon),
      );

  Future<void> _removePage() async {
    final ok = await _confirm(
      'Excluir esta página?',
      'Os botões dela serão removidos.',
      'Excluir',
    );
    if (!ok || !mounted) return;
    final at = ref.read(deckControllerProvider).pages.indexOf(widget.page);
    ref.read(activeSubPageProvider.notifier).select(at > 0 ? at - 1 : 0);
    await _ctl.removePage(widget.page);
  }

  /// Liga os botões de fábrica assim que há layout e o deck sincronizou.
  void _bindSoon(Orient o) {
    SchedulerBinding.instance.addPostFrameCallback((_) {
      if (mounted) unawaited(_runner.bindUnbound(o));
    });
  }

  /// Pede os ícones dos botões de app que ainda não têm.
  void _iconsSoon(List<GridItem> items) {
    SchedulerBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final icons = ref.read(deckIconsProvider.notifier);
      final view = ref.read(deckFeedProvider);
      for (final g in items) {
        final b = DeckButton.of(g);
        final id = b.actionId;
        // Antes da aprovação o PC não entrega ícone: não gaste o pedido.
        if (id == null || view.stateOf(id)?.approval != Approval.ok) continue;
        if (_hasIcon(b.kind)) unawaited(icons.load(id));
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final o = _orientOf(context);
    // Mantém o sinal de primeiro plano observado desde o início.
    ref.watch(appForegroundProvider);
    final synced = ref.watch(deckFeedProvider).synced;
    final st = ref.watch(deckControllerProvider);
    final items = st.of(o, widget.page);
    if (items == null) {
      _loadSoon(o);
      return const SizedBox.shrink();
    }
    if (synced && !st.editing && widget.page == screenDeck) _bindSoon(o);
    if (synced) _iconsSoon(items);
    return Column(
      children: [
        _toolbar(st, o),
        Expanded(
          child: DeckGrid(
            orient: o,
            items: items,
            editing: st.editing,
            onTap: (g) => unawaited(_tap(o, g)),
            onRemove: (g) => unawaited(_ctl.remove(o, g.id)),
            onHold: (g) => unawaited(_hold(o, g)),
            onDrop: (id, c, r) => unawaited(_ctl.move(o, id, c, r)),
          ),
        ),
      ],
    );
  }

  Widget _toolbar(DeckLayoutState st, Orient o) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: 8),
    child: Row(
      children: [
        Expanded(child: _heading(st)),
        if (st.editing && st.pages.length > 1) ...[
          _pageButton(
            Icons.chevron_left,
            'Mover página para antes',
            () => unawaited(_movePage(-1)),
          ),
          _pageButton(
            Icons.chevron_right,
            'Mover página para depois',
            () => unawaited(_movePage(1)),
          ),
        ],
        if (st.editing) ..._editActions(o) else _editButton(),
      ],
    ),
  );

  /// Em edição, tocar no título renomeia a página.
  Widget _heading(DeckLayoutState st) {
    final text = Text(
      _title(st),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: const TextStyle(fontSize: kDeckMinFont),
    );
    if (!st.editing) return text;
    return Tooltip(
      message: 'Renomear página',
      child: InkWell(
        onTap: () => unawaited(_renamePage()),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: kDeckMinTouch),
          child: Row(
            children: [
              const Icon(Icons.drive_file_rename_outline),
              const SizedBox(width: 8),
              Expanded(child: text),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _renamePage() async {
    final current = ref.read(deckControllerProvider).names[widget.page] ?? '';
    final name = await showDialog<String>(
      context: context,
      builder: (_) => _NameDialog(current),
    );
    if (name != null && mounted) await _ctl.renamePage(widget.page, name);
  }

  String _title(DeckLayoutState st) {
    final n = st.pages.length;
    final at = st.pages.indexOf(widget.page) + 1;
    final name = st.names[widget.page];
    final count = n > 1 ? '$at de $n' : '';
    final where = name == null
        ? (n > 1 ? 'Página $count' : '')
        : (n > 1 ? '$name · $count' : name);
    if (!st.editing) return where;
    return 'Editando: ${where.isEmpty ? 'toque para nomear' : where}';
  }

  Widget _editButton() => TextButton.icon(
        style: TextButton.styleFrom(
          minimumSize: const Size(kDeckMinTouch, kDeckMinTouch),
        ),
        onPressed: _ctl.startEditing,
        icon: const Icon(Icons.edit),
        label: const Text('Editar'),
      );

  List<Widget> _editActions(Orient o) => [
        IconButton(
          tooltip: 'Adicionar botão',
          iconSize: 28,
          constraints: const BoxConstraints(
            minWidth: kDeckMinTouch,
            minHeight: kDeckMinTouch,
          ),
          onPressed: () => unawaited(_add(o)),
          icon: const Icon(Icons.add),
        ),
        IconButton(
          tooltip: 'Nova página',
          iconSize: 28,
          constraints: const BoxConstraints(
            minWidth: kDeckMinTouch,
            minHeight: kDeckMinTouch,
          ),
          onPressed: () => unawaited(_addPage()),
          icon: const Icon(Icons.post_add),
        ),
        if (widget.page != screenDeck)
          IconButton(
            tooltip: 'Excluir página',
            iconSize: 28,
            constraints: const BoxConstraints(
              minWidth: kDeckMinTouch,
              minHeight: kDeckMinTouch,
            ),
            onPressed: () => unawaited(_removePage()),
            icon: const Icon(Icons.delete_outline),
          ),
        FilledButton(
          style: FilledButton.styleFrom(
            minimumSize: const Size(kDeckMinTouch, kDeckMinTouch),
          ),
          onPressed: _ctl.finishEditing,
          child: const Text('Concluir'),
        ),
      ];
}

class _NameDialog extends StatefulWidget {
  const _NameDialog(this.initial);
  final String initial;

  @override
  State<_NameDialog> createState() => _NameDialogState();
}

class _NameDialogState extends State<_NameDialog> {
  late final _text = TextEditingController(text: widget.initial);

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  void _save() => Navigator.of(context).pop(_text.text);

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: const Text('Nome da página'),
    scrollable: true,
    content: TextField(
      controller: _text,
      autofocus: true,
      maxLength: 24,
      textCapitalization: TextCapitalization.sentences,
      decoration: const InputDecoration(hintText: 'Vazio volta ao número'),
      onSubmitted: (_) => _save(),
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.of(context).pop(),
        child: const Text('Cancelar'),
      ),
      FilledButton(onPressed: _save, child: const Text('Salvar')),
    ],
  );
}
