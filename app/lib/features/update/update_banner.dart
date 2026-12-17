import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../app_shell.dart';
import '../../connection/connection.dart';
import 'app_update.dart';

/// Botões do topo: atualizar o app e ligar o PC desligado.
class TopActions extends ConsumerWidget {
  const TopActions({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final st = ref.watch(appUpdateProvider);
    final conn = ref.watch(shownConnStatusProvider);
    final off = conn == ConnState.offline || conn == ConnState.reconnecting;
    final update = ref.read(appUpdateProvider.notifier);
    final narrow = !isLandscape(context);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (st.offer != null)
          _action(
            narrow,
            Icons.system_update,
            st.busy ? 'Baixando…' : (st.error ?? 'Atualizar app'),
            st.busy ? null : () => unawaited(update.install()),
          ),
        // Versões diferentes e nada a instalar: o antigo é o servidor.
        if (conn == ConnState.versionMismatch && st.offer == null)
          _action(narrow, Icons.warning, 'Atualize o servidor no PC', null),
        if (off && st.mac != null)
          _action(
            narrow,
            Icons.power_settings_new,
            'Ligar o PC',
            () => unawaited(update.wake()),
          ),
      ],
    );
  }
}

/// Na vertical não cabe texto ao lado do indicador de conexão: só o ícone.
Widget _action(bool narrow, IconData icon, String label, VoidCallback? tap) =>
    narrow
    ? IconButton(tooltip: label, onPressed: tap, icon: Icon(icon))
    : TextButton.icon(onPressed: tap, icon: Icon(icon), label: Text(label));
