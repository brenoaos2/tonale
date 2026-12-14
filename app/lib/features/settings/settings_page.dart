import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../app_shell.dart';
import '../../connection/connection.dart';
import '../../connection/server_store.dart';
import '../../theme/theme_codec.dart';
import '../../theme/theme_spec.dart';
import '../../theme/theme_store.dart';
import '../dashboard/dashboard_constants.dart';
import '../dashboard/dashboard_controller.dart';
import 'settings.dart';

/// Aba de ajustes para o [AppShell].
final AppTab settingsTab = AppTab(
  id: tabSettings,
  label: 'Ajustes',
  icon: Icons.settings,
  builder: (_) => const SettingsPage(),
);

final serverRecordProvider = FutureProvider<ServerRecord?>((ref) {
  ref.watch(connStatusProvider);
  return ref.watch(serverStoreProvider).load();
});

void _toast(BuildContext context, String text) {
  if (!context.mounted) return;
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(text)));
}

class SettingsPage extends StatelessWidget {
  const SettingsPage({super.key});

  @override
  Widget build(BuildContext context) => ListView(
    padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
    children: const [
      _ServerSection(),
      _PanelSection(),
      _ThemeSection(),
      _ScreenSection(),
    ],
  );
}

class _Title extends StatelessWidget {
  const _Title(this.text);
  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 16, bottom: 8),
    child: Text(
      text,
      style: TextStyle(
        fontSize: kMinFontSize + 2,
        fontWeight: FontWeight.bold,
        color: Theme.of(context).colorScheme.primary,
      ),
    ),
  );
}

const ButtonStyle _touch = ButtonStyle(
  minimumSize: WidgetStatePropertyAll(Size(kMinTouchTarget, kMinTouchTarget)),
);

// ------------------------------------------------------------------ servidor

class _ServerSection extends ConsumerWidget {
  const _ServerSection();

  Future<void> _pair(BuildContext context, WidgetRef ref) async {
    final error = await ref.read(pairActionProvider)(context);
    ref.invalidate(pairedProvider);
    ref.invalidate(serverRecordProvider);
    if (error != null && context.mounted) _toast(context, error);
  }

  Future<void> _manual(BuildContext context, WidgetRef ref) async {
    final conn = ref.read(serverConnectionProvider);
    final address = await showDialog<({String host, int? port})>(
      context: context,
      builder: (_) => const _AddressDialog(),
    );
    if (address == null) return;
    final ok = await conn.useAddress(address.host, port: address.port);
    if (!context.mounted) return;
    _toast(
      context,
      ok
          ? 'Conectado.'
          : 'Não encontrei o PC pareado nesse endereço. '
                'O primeiro pareamento é sempre pelo QR.',
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final rec = ref.watch(serverRecordProvider).value;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _Title('Computador'),
        Text(
          rec?.cred == null
              ? 'Nenhum PC pareado.'
              : '${rec!.name ?? 'PC'} · ${rec.host}:${rec.port}',
        ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            FilledButton.icon(
              style: _touch,
              onPressed: () => unawaited(_pair(context, ref)),
              icon: const Icon(Icons.qr_code_scanner),
              label: const Text('Ler QR do PC'),
            ),
            OutlinedButton(
              style: _touch,
              onPressed: () => unawaited(_manual(context, ref)),
              child: const Text('Endereço manual'),
            ),
          ],
        ),
      ],
    );
  }
}

class _AddressDialog extends StatefulWidget {
  const _AddressDialog();

  @override
  State<_AddressDialog> createState() => _AddressDialogState();
}

class _AddressDialogState extends State<_AddressDialog> {
  final _text = TextEditingController();
  String? _error;

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  void _submit() {
    final address = parseAddress(_text.text);
    if (address == null) {
      setState(() => _error = 'Use IP ou IP:porta.');
      return;
    }
    Navigator.of(context).pop(address);
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: const Text('Endereço do PC'),
    content: TextField(
      controller: _text,
      autocorrect: false,
      keyboardType: TextInputType.url,
      onSubmitted: (_) => _submit(),
      decoration: InputDecoration(
        hintText: '192.168.0.10:47821',
        errorText: _error,
      ),
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.of(context).pop(),
        child: const Text('Cancelar'),
      ),
      FilledButton(onPressed: _submit, child: const Text('Conectar')),
    ],
  );
}

// -------------------------------------------------------------------- painel

class _PanelSection extends ConsumerWidget {
  const _PanelSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final s = ref.watch(settingsProvider);
    final ctl = ref.read(settingsProvider.notifier);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _Title('Painel'),
        OutlinedButton.icon(
          style: _touch,
          onPressed: () {
            ref.read(dashboardControllerProvider.notifier).startEditing();
            ref.read(activeTabProvider.notifier).select(tabDashboard);
          },
          icon: const Icon(Icons.dashboard_customize),
          label: const Text('Editar widgets do painel'),
        ),
        const SizedBox(height: 8),
        Text('Atualização: ${_rate(s.hz)} por segundo'),
        Slider(
          min: kMinHz,
          max: kMaxHz,
          divisions: 9,
          value: s.hz,
          label: _rate(s.hz),
          onChanged: (v) => unawaited(ctl.set(s.copyWith(hz: v))),
        ),
      ],
    );
  }
}

String _rate(double hz) =>
    hz.toStringAsFixed(hz == hz.roundToDouble() ? 0 : 1).replaceAll('.', ',');

// ---------------------------------------------------------------------- tema

class _ThemeSection extends ConsumerWidget {
  const _ThemeSection();

  Future<void> _import(BuildContext context, ThemeController ctl) async {
    try {
      await ctl.importFromClipboard();
      if (context.mounted) _toast(context, 'Tema importado.');
    } on ThemeFormatException catch (e) {
      if (context.mounted) _toast(context, 'Tema inválido: ${e.message}');
    }
  }

  Future<void> _export(BuildContext context, ThemeController ctl) async {
    await ctl.exportToClipboard();
    if (context.mounted) _toast(context, 'Tema copiado.');
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = ref.watch(themeControllerProvider).value ?? defaultTheme;
    final ctl = ref.read(themeControllerProvider.notifier);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _Title('Aparência'),
        Wrap(
          spacing: 8,
          children: [
            for (final t in builtinThemes)
              ChoiceChip(
                avatar: CircleAvatar(backgroundColor: t.accent),
                label: Text(t.name),
                selected: t.name == theme.name,
                onSelected: (_) =>
                    unawaited(ctl.set(t.copyWith(mode: theme.mode))),
              ),
          ],
        ),
        const SizedBox(height: 8),
        SegmentedButton<ThemeModeSpec>(
          style: _touch,
          segments: const [
            ButtonSegment(value: ThemeModeSpec.dark, label: Text('Escuro')),
            ButtonSegment(value: ThemeModeSpec.light, label: Text('Claro')),
            ButtonSegment(value: ThemeModeSpec.auto, label: Text('Sistema')),
          ],
          selected: {theme.mode},
          onSelectionChanged: (v) =>
              unawaited(ctl.set(theme.copyWith(mode: v.single))),
        ),
        Wrap(
          spacing: 8,
          children: [
            TextButton(
              style: _touch,
              onPressed: () => unawaited(_import(context, ctl)),
              child: const Text('Importar tema'),
            ),
            TextButton(
              style: _touch,
              onPressed: () => unawaited(_export(context, ctl)),
              child: const Text('Exportar tema'),
            ),
          ],
        ),
      ],
    );
  }
}

// ---------------------------------------------------------------------- tela

class _ScreenSection extends ConsumerWidget {
  const _ScreenSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final s = ref.watch(settingsProvider);
    void set(Settings next) =>
        unawaited(ref.read(settingsProvider.notifier).set(next));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _Title('Tela'),
        SegmentedButton<OrientationMode>(
          style: _touch,
          segments: const [
            ButtonSegment(
              value: OrientationMode.landscape,
              label: Text('Horizontal'),
            ),
            ButtonSegment(
              value: OrientationMode.portrait,
              label: Text('Vertical'),
            ),
            ButtonSegment(value: OrientationMode.auto, label: Text('Auto')),
          ],
          selected: {s.orientation},
          onSelectionChanged: (v) => set(s.copyWith(orientation: v.single)),
        ),
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: const Text('Modo mesa'),
          subtitle: const Text('Tela sempre ligada, escurece sem toque'),
          value: s.deskMode,
          onChanged: (v) => set(s.copyWith(deskMode: v)),
        ),
        if (s.deskMode)
          Wrap(
            spacing: 8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              const Text('Escurecer após'),
              for (final m in kDimMinutes)
                ChoiceChip(
                  label: Text('$m min'),
                  selected: m == s.dimMinutes,
                  onSelected: (_) => set(s.copyWith(dimMinutes: m)),
                ),
            ],
          ),
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: const Text('Proteção OLED'),
          subtitle: const Text('Desloca o conteúdo alguns pixels por minuto'),
          value: s.oledProtection,
          onChanged: (v) => set(s.copyWith(oledProtection: v)),
        ),
      ],
    );
  }
}
