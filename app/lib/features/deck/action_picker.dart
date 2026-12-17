import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../protocol/messages.dart';
import 'action_forms.dart';
import 'catalog_pager.dart';
import 'deck_api.dart';
import 'deck_constants.dart';
import 'deck_model.dart';

/// Item do catálogo do servidor para volume de app.
const String itemAppVolume = 'audio:appvolume';

enum _Flow { catalog, appVolume, url, hotkey, exec }

class _Category {
  const _Category(
    this.title,
    this.hint,
    this.flow, [
    this.kinds = const {},
    this.prefix = '',
  ]);
  final String title;
  final String hint;
  final _Flow flow;
  final Set<String> kinds;
  final String prefix;
}

const List<_Category> _categories = [
  _Category(
    'Salvos no PC',
    'atalhos e comandos criados no computador',
    _Flow.catalog,
    {DeckKind.hotkey, DeckKind.exec, DeckKind.url},
    'preset:',
  ),
  _Category('Abrir aplicativo', 'catálogo do PC', _Flow.catalog,
      {DeckKind.app}),
  _Category('Volume e mudo', 'volume geral do PC', _Flow.catalog,
      {DeckKind.volume, DeckKind.mute}),
  _Category('Mídia', 'play, próxima, anterior', _Flow.catalog,
      {DeckKind.media}),
  _Category('Microfone', 'mudo e troca de microfone', _Flow.catalog,
      {DeckKind.micMute, DeckKind.mic}),
  _Category('Acessibilidade', 'lupa, teclado virtual, narrador', _Flow.catalog,
      {DeckKind.a11y}),
  _Category('Energia', 'desligar e reiniciar; exige aprovação no PC',
      _Flow.catalog, {DeckKind.power}),
  _Category('Volume de um app', 'escolha o app', _Flow.appVolume,
      {DeckKind.app}),
  _Category('Abrir URL', 'exige aprovação no PC', _Flow.url),
  _Category('Atalho de teclado', 'exige aprovação no PC', _Flow.hotkey),
];

const _Category _execCategory =
    _Category('Executar comando', 'exige aprovação no PC', _Flow.exec);

/// Navegadores instalados no PC. Vêm no fim do catálogo: percorre as páginas.
final browsersProvider = FutureProvider.autoDispose<List<CatalogItem>>((
  ref,
) async {
  final api = ref.read(deckApiProvider);
  final found = <CatalogItem>[];
  var offset = 0;
  while (true) {
    final page = await api.catalog(q: '', offset: offset, limit: 100);
    found.addAll(page.items.where((i) => i.kind == 'browser'));
    offset += page.items.length;
    if (page.items.isEmpty || offset >= page.total) return found;
  }
});

/// Abre o seletor; nulo se o usuário desistir.
Future<PickedAction?> showActionPicker(BuildContext context) =>
    showModalBottomSheet<PickedAction>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (_) => const FractionallySizedBox(
        heightFactor: 0.92,
        child: ActionPicker(),
      ),
    );

class ActionPicker extends ConsumerStatefulWidget {
  const ActionPicker({super.key});

  @override
  ConsumerState<ActionPicker> createState() => _ActionPickerState();
}

class _ActionPickerState extends ConsumerState<ActionPicker> {
  _Category? _cat;

  void _done(PickedAction? p) {
    if (p != null) Navigator.of(context).pop(p);
  }

  @override
  Widget build(BuildContext context) {
    final cat = _cat;
    if (cat == null) return _categoryList();
    return switch (cat.flow) {
      _Flow.catalog || _Flow.appVolume => _CatalogStep(
          category: cat,
          onBack: () => setState(() => _cat = null),
          onPicked: _done,
        ),
      _ => ActionForm(
          kind: switch (cat.flow) {
            _Flow.url => FormKind.url,
            _Flow.hotkey => FormKind.hotkey,
            _ => FormKind.exec,
          },
          onBack: () => setState(() => _cat = null),
          onDone: _done,
          browsers: cat.flow == _Flow.url
              ? ref.watch(browsersProvider).value ?? const []
              : const [],
        ),
    };
  }

  Widget _categoryList() {
    final exec = ref.watch(execAllowedProvider).value ?? false;
    final cats = [..._categories, if (exec) _execCategory];
    return ListView(
      children: [
        const Padding(
          padding: EdgeInsets.all(16),
          child: Text(
            'Novo botão · escolha a ação',
            style: TextStyle(fontSize: kDeckMinFont + 2),
          ),
        ),
        for (final c in cats)
          ListTile(
            minTileHeight: kDeckMinTouch,
            title: Text(c.title),
            subtitle: Text(c.hint),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => setState(() => _cat = c),
          ),
      ],
    );
  }
}

class _CatalogStep extends ConsumerStatefulWidget {
  const _CatalogStep({
    required this.category,
    required this.onBack,
    required this.onPicked,
  });

  final _Category category;
  final VoidCallback onBack;
  final ValueChanged<PickedAction?> onPicked;

  @override
  ConsumerState<_CatalogStep> createState() => _CatalogStepState();
}

class _CatalogStepState extends ConsumerState<_CatalogStep> {
  late final CatalogPager _pager;
  final _scroll = ScrollController();
  Timer? _debounce;

  @override
  void initState() {
    super.initState();
    _pager = CatalogPager(
      ref.read(deckApiProvider),
      kinds: widget.category.kinds,
      prefix: widget.category.prefix,
    )
      ..addListener(() => setState(() {}));
    _scroll.addListener(_maybeMore);
    unawaited(_pager.search(''));
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _scroll.dispose();
    _pager.dispose();
    super.dispose();
  }

  void _maybeMore() {
    final p = _scroll.position;
    if (p.pixels >= p.maxScrollExtent - 200) unawaited(_pager.loadMore());
  }

  void _onQuery(String q) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 300), () {
      unawaited(_pager.search(q));
    });
  }

  Future<void> _pick(CatalogItem it) async {
    final picked = await _resolve(it);
    widget.onPicked(picked);
  }

  Future<PickedAction?> _resolve(CatalogItem it) async {
    final appVol = widget.category.flow == _Flow.appVolume;
    final needsStep = appVol || it.kind == DeckKind.volume;
    final step = needsStep ? await askStep(context) : null;
    if (needsStep && step == null) return null;
    if (!appVol) {
      return PickedAction(
          item: it.item, kind: it.kind, label: it.label, icon: it.icon, step: step);
    }
    return PickedAction(
      item: itemAppVolume,
      kind: DeckKind.appVolume,
      label: 'Vol. ${it.label}',
      icon: 'tune',
      params: {'app': it.item},
      step: step,
    );
  }

  @override
  Widget build(BuildContext context) => Column(
        children: [
          Row(
            children: [
              IconButton(
                tooltip: 'Voltar',
                constraints: const BoxConstraints(
                    minWidth: kDeckMinTouch, minHeight: kDeckMinTouch),
                onPressed: widget.onBack,
                icon: const Icon(Icons.arrow_back),
              ),
              Expanded(
                child: TextField(
                  onChanged: _onQuery,
                  decoration: InputDecoration(
                    hintText: 'Buscar em ${widget.category.title}',
                    prefixIcon: const Icon(Icons.search),
                  ),
                ),
              ),
            ],
          ),
          Expanded(child: _list()),
        ],
      );

  Widget _list() {
    final items = _pager.items;
    if (items.isEmpty && !_pager.loading) {
      return Center(child: Text(_pager.error ?? 'Nada encontrado.'));
    }
    return ListView.builder(
      controller: _scroll,
      itemCount: items.length + (_pager.loading ? 1 : 0),
      itemBuilder: (_, i) => i >= items.length
          ? const Padding(
              padding: EdgeInsets.all(16),
              child: Center(child: CircularProgressIndicator()),
            )
          : _tile(items[i]),
    );
  }

  Widget _tile(CatalogItem it) => ListTile(
        minTileHeight: kDeckMinTouch,
        enabled: it.available,
        title: Text(it.label),
        subtitle: it.available ? null : const Text(DeckText.unavailable),
        onTap: it.available ? () => unawaited(_pick(it)) : null,
      );
}

/// Pergunta se o botão aumenta ou diminui o volume; nulo se desistir.
Future<int?> askStep(BuildContext context) => showDialog<int>(
      context: context,
      builder: (ctx) => SimpleDialog(
        title: const Text('Este botão deve…'),
        children: [
          SimpleDialogOption(
            onPressed: () => Navigator.of(ctx).pop(kVolumeStep),
            child: const Text('Aumentar o volume'),
          ),
          SimpleDialogOption(
            onPressed: () => Navigator.of(ctx).pop(-kVolumeStep),
            child: const Text('Diminuir o volume'),
          ),
        ],
      ),
    );
