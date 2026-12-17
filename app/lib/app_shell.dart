import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'connection/connection.dart';
import 'connection/rediscovery.dart';
import 'features/dashboard/dashboard_constants.dart';
import 'features/pairing/qr_scanner_page.dart';
import 'features/update/update_banner.dart';

const String tabDashboard = 'dashboard';
const String tabDeck = 'deck';
const String tabSettings = 'settings';

/// Uma aba do app. Outras tarefas (deck, configuração) entregam o seu
/// [AppTab] e o passam a [AppShell]; o shell não precisa mudar.
class AppTab {
  const AppTab({
    required this.id,
    required this.label,
    required this.icon,
    required this.builder,
    this.pages,
    this.pageBuilder,
    this.locked,
  });

  /// Ids das páginas da aba, percorridas arrastando para os lados.
  final List<String> Function(WidgetRef ref)? pages;
  final Widget Function(String page)? pageBuilder;

  /// Verdadeiro trava o arrasto entre telas (modo edição).
  final bool Function(WidgetRef ref)? locked;

  final String id;
  final String label;
  final IconData icon;
  final WidgetBuilder builder;
}

/// Aba de espaço reservado, até a tarefa dona da aba entregar a tela.
AppTab placeholderTab(String id, String label, IconData icon) => AppTab(
      id: id,
      label: label,
      icon: icon,
      builder: (_) => Center(
        child: Text(
          '$label (em breve)',
          style: const TextStyle(fontSize: kMinFontSize + 4),
        ),
      ),
    );

// ------------------------------------------------------------------ estado

class ActiveTab extends Notifier<String> {
  @override
  String build() => tabDashboard;

  void select(String id) => state = id;
}

final activeTabProvider =
    NotifierProvider<ActiveTab, String>(ActiveTab.new);

/// Página dentro da aba ativa.
class ActiveSubPage extends Notifier<int> {
  @override
  int build() => 0;

  void select(int i) => state = i;
}

final activeSubPageProvider =
    NotifierProvider<ActiveSubPage, int>(ActiveSubPage.new);

bool _isForeground(AppLifecycleState? s) =>
    s != AppLifecycleState.paused &&
    s != AppLifecycleState.hidden &&
    s != AppLifecycleState.detached;

/// Falso quando o app está em segundo plano.
class AppForeground extends Notifier<bool> with WidgetsBindingObserver {
  @override
  bool build() {
    WidgetsBinding.instance.addObserver(this);
    ref.onDispose(() => WidgetsBinding.instance.removeObserver(this));
    return _isForeground(WidgetsBinding.instance.lifecycleState);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) =>
      this.state = _isForeground(state);
}

final appForegroundProvider =
    NotifierProvider<AppForeground, bool>(AppForeground.new);

/// Sinal de visibilidade da aba [id]: ativa e com o app em primeiro plano.
/// As abas assinam seus tópicos só enquanto isto for verdadeiro.
final tabVisibleProvider = Provider.family<bool, String>(
  (ref, id) =>
      ref.watch(activeTabProvider) == id && ref.watch(appForegroundProvider),
);

/// Estado atual da conexão (o stream não repete o valor corrente).
final connStatusProvider = Provider<ConnState>((ref) {
  final streamed = ref.watch(connStateProvider).value;
  return streamed ?? ref.watch(serverConnectionProvider).current;
});

/// Quanto uma queda precisa durar para aparecer na tela.
const Duration reconnectGrace = Duration(seconds: 4);

/// Estado mostrado ao usuário: uma reconexão rápida não pisca na tela.
class ShownConnStatus extends Notifier<ConnState> {
  Timer? _timer;

  @override
  ConnState build() {
    ref.onDispose(() => _timer?.cancel());
    ref.listen(connStatusProvider, (_, next) => _follow(next));
    return ref.read(connStatusProvider);
  }

  void _follow(ConnState next) {
    if (next == ConnState.reconnecting && state == ConnState.online) {
      _timer ??= Timer(reconnectGrace, () => state = ConnState.reconnecting);
      return;
    }
    // "conectando" no meio da folga ainda é a mesma queda.
    if (next == ConnState.connecting && _timer?.isActive == true) return;
    _timer?.cancel();
    _timer = null;
    state = next;
  }
}

final shownConnStatusProvider = NotifierProvider<ShownConnStatus, ConnState>(
  ShownConnStatus.new,
);

/// Há credencial guardada? Reavalia a cada mudança de estado da conexão.
final pairedProvider = FutureProvider<bool>((ref) async {
  ref.watch(connStatusProvider);
  final rec = await ref.watch(serverStoreProvider).load();
  return rec?.cred != null;
});

/// Inicia a conexão uma vez, ao montar o shell.
final connectionBootProvider = Provider<void>((ref) {
  unawaited(ref.read(serverConnectionProvider).start());
});

/// Abre o leitor de QR e pareia; devolve a mensagem de erro, se houver.
typedef PairAction = Future<String?> Function(BuildContext context);

final pairActionProvider = Provider<PairAction>(
  (ref) => (context) =>
      scanAndPair(context, ref.read(serverConnectionProvider)),
);

// ------------------------------------------------------------ indicador

const Color _okColor = Color(0xFF3DDC97);
const Color _warnColor = Color(0xFFFBBF24);
const Color _badColor = Color(0xFFFF6B6B);

String connLabel(ConnState s) => switch (s) {
      ConnState.online => 'Online',
      ConnState.connecting => 'Conectando…',
      ConnState.reconnecting => 'Reconectando…',
      ConnState.offline => 'Offline',
      ConnState.versionMismatch => 'Versão incompatível',
      ConnState.revoked => 'Acesso revogado',
      ConnState.certChanged => 'Certificado mudou',
    };

Color connColor(ConnState s) => switch (s) {
      ConnState.online => _okColor,
      ConnState.connecting || ConnState.reconnecting => _warnColor,
      _ => _badColor,
    };

class ConnectionIndicator extends ConsumerWidget {
  const ConnectionIndicator({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final s = ref.watch(shownConnStatusProvider);
    final color = connColor(s);
    return Semantics(
      label: 'Conexão: ${connLabel(s)}',
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 6, 12, 2),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.end,
          children: [
            Icon(Icons.circle, size: 12, color: color),
            const SizedBox(width: 6),
            Text(
              connLabel(s),
              style: TextStyle(fontSize: kMinFontSize, color: color),
            ),
          ],
        ),
      ),
    );
  }
}

// -------------------------------------------------------------- pareamento

class PairCta extends ConsumerWidget {
  const PairCta({super.key});

  Future<void> _pair(BuildContext context, WidgetRef ref) async {
    final error = await ref.read(pairActionProvider)(context);
    ref.invalidate(pairedProvider);
    if (error != null && context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(error)));
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final message = ref.watch(connStatusProvider).message ??
        'Nenhum PC pareado. Abra a página do servidor no PC e leia o QR.';
    return ColoredBox(
      color: Theme.of(context).scaffoldBackgroundColor,
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                message,
                textAlign: TextAlign.center,
                style: const TextStyle(fontSize: kMinFontSize + 2),
              ),
              const SizedBox(height: 16),
              FilledButton.icon(
                style: FilledButton.styleFrom(
                  minimumSize: const Size(kMinTouchTarget, 56),
                ),
                onPressed: () => _pair(context, ref),
                icon: const Icon(Icons.qr_code_scanner),
                label: const Text('Parear com o PC'),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

// ------------------------------------------------------------------- shell

bool isLandscape(BuildContext context) {
  final size = MediaQuery.sizeOf(context);
  return size.width > size.height;
}

const Key menuButtonKey = Key('menu.button');

/// Faixa na borda onde o arrasto abre o menu.
const double _edgeWidth = 24;

/// Telas com o menu escondido: abre pelo ícone ou arrastando da borda
/// (esquerda na horizontal, de baixo na vertical) e fecha ao escolher a aba,
/// tocar fora ou voltar.
class AppShell extends ConsumerStatefulWidget {
  const AppShell({super.key, required this.tabs});

  final List<AppTab> tabs;

  @override
  ConsumerState<AppShell> createState() => _AppShellState();
}

class _AppShellState extends ConsumerState<AppShell> {
  bool _open = false;

  void _menu(bool open) {
    if (_open != open) setState(() => _open = open);
  }

  void _select(int i) {
    ref.read(activeSubPageProvider.notifier).select(0);
    ref.read(activeTabProvider.notifier).select(widget.tabs[i].id);
    _menu(false);
  }

  @override
  Widget build(BuildContext context) {
    ref.watch(connectionBootProvider);
    ref.watch(rediscoveryProvider);
    final active = ref.watch(activeTabProvider);
    final found = widget.tabs.indexWhere((t) => t.id == active);
    final index = found < 0 ? 0 : found;
    final landscape = isLandscape(context);
    return PopScope(
      canPop: !_open,
      onPopInvokedWithResult: (didPop, _) => _menu(false),
      child: Scaffold(
        body: SafeArea(
          child: Stack(
            children: [
              Positioned.fill(
                child: _Body(
                  tabs: widget.tabs,
                  index: index,
                  onMenu: () => _menu(true),
                ),
              ),
              if (_open) ..._menuLayers(index, landscape) else _edge(landscape),
            ],
          ),
        ),
      ),
    );
  }

  Widget _edge(bool landscape) => Positioned(
    left: 0,
    bottom: 0,
    top: landscape ? 0 : null,
    right: landscape ? null : 0,
    width: landscape ? _edgeWidth : null,
    height: landscape ? null : _edgeWidth,
    child: GestureDetector(
      // Translúcido: o toque continua chegando ao que está por baixo.
      behavior: HitTestBehavior.translucent,
      onHorizontalDragUpdate: landscape ? (d) => _pull(d.delta.dx) : null,
      onVerticalDragUpdate: landscape ? null : (d) => _pull(-d.delta.dy),
    ),
  );

  void _pull(double inward) {
    if (inward > 0) _menu(true);
  }

  List<Widget> _menuLayers(int index, bool landscape) => [
    Positioned.fill(
      child: GestureDetector(
        onTap: () => _menu(false),
        child: const ColoredBox(color: Colors.black54),
      ),
    ),
    if (landscape)
      Positioned(
        left: 0,
        top: 0,
        bottom: 0,
        child: _rail(widget.tabs, index, _select),
      )
    else
      Positioned(
        left: 0,
        right: 0,
        bottom: 0,
        child: _bar(widget.tabs, index, _select),
      ),
  ];
}

Widget _rail(List<AppTab> tabs, int index, ValueChanged<int> select) =>
    NavigationRail(
      selectedIndex: index,
      onDestinationSelected: select,
      labelType: NavigationRailLabelType.all,
      destinations: [
        for (final t in tabs)
          NavigationRailDestination(icon: Icon(t.icon), label: Text(t.label)),
      ],
    );

Widget _bar(List<AppTab> tabs, int index, ValueChanged<int> select) =>
    NavigationBar(
      selectedIndex: index,
      onDestinationSelected: select,
      destinations: [
        for (final t in tabs)
          NavigationDestination(icon: Icon(t.icon), label: t.label),
      ],
    );

/// Uma tela do carrossel: a aba e a página dentro dela.
typedef _Screen = ({int tab, int sub, Widget Function() build});

class _Body extends ConsumerStatefulWidget {
  const _Body({required this.tabs, required this.index, required this.onMenu});

  final List<AppTab> tabs;
  final int index;
  final VoidCallback onMenu;

  @override
  ConsumerState<_Body> createState() => _BodyState();
}

class _BodyState extends ConsumerState<_Body> {
  PageController? _pages;
  List<_Screen> _screens = const [];

  @override
  void dispose() {
    _pages?.dispose();
    super.dispose();
  }

  List<_Screen> _build(BuildContext context) => [
    for (var t = 0; t < widget.tabs.length; t++) ..._screensOf(context, t),
  ];

  List<_Screen> _screensOf(BuildContext context, int t) {
    final tab = widget.tabs[t];
    final ids = tab.pages?.call(ref);
    if (ids == null) {
      return [(tab: t, sub: 0, build: () => Builder(builder: tab.builder))];
    }
    return [
      for (var i = 0; i < ids.length; i++)
        (tab: t, sub: i, build: () => tab.pageBuilder!(ids[i])),
    ];
  }

  /// Posição no carrossel da aba e página escolhidas.
  int _target() {
    final sub = ref.watch(activeSubPageProvider);
    final mine = [
      for (var i = 0; i < _screens.length; i++)
        if (_screens[i].tab == widget.index) i,
    ];
    return mine[sub.clamp(0, mine.length - 1)];
  }

  void _moved(int i) {
    final s = _screens[i];
    ref.read(activeSubPageProvider.notifier).select(s.sub);
    ref.read(activeTabProvider.notifier).select(widget.tabs[s.tab].id);
  }

  /// Leva o carrossel à tela escolhida pelo menu ou por uma página nova.
  void _follow(int target) {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final c = _pages;
      if (!mounted || c == null || !c.hasClients) return;
      if (c.position.isScrollingNotifier.value) return;
      if (c.page?.round() != target) c.jumpToPage(target);
    });
  }

  @override
  Widget build(BuildContext context) {
    final unpaired = ref.watch(pairedProvider).value == false ||
        ref.watch(connStatusProvider).needsPairing;
    final showCta = unpaired && widget.tabs[widget.index].id != tabSettings;
    final locked = [
      for (final t in widget.tabs) t.locked?.call(ref) ?? false,
    ].contains(true);
    _screens = _build(context);
    final target = _target();
    _pages ??= PageController(initialPage: target);
    _follow(target);
    return Column(
      children: [
        Row(
          children: [
            IconButton(
              key: menuButtonKey,
              tooltip: 'Menu',
              constraints: const BoxConstraints(
                minWidth: kMinTouchTarget,
                minHeight: kMinTouchTarget,
              ),
              onPressed: widget.onMenu,
              icon: const Icon(Icons.menu),
            ),
            const Spacer(),
            const TopActions(),
            const ConnectionIndicator(),
          ],
        ),
        Expanded(
          child: Stack(
            children: [
              PageView(
                controller: _pages,
                physics: locked
                    ? const NeverScrollableScrollPhysics()
                    : const PageScrollPhysics(),
                onPageChanged: _moved,
                children: [for (final s in _screens) s.build()],
              ),
              if (showCta) const Positioned.fill(child: PairCta()),
            ],
          ),
        ),
      ],
    );
  }
}
