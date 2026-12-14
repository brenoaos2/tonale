import 'package:flutter/scheduler.dart' show SchedulerBinding;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../app_shell.dart';
import '../../layout/layout_model.dart';
import 'dashboard_controller.dart';
import 'dashboard_grid.dart';
import 'edit_mode.dart';
import 'metrics_feed.dart';

/// Aba do dashboard para o [AppShell].
final AppTab dashboardTab = AppTab(
  id: tabDashboard,
  label: 'Painel',
  icon: Icons.dashboard,
  builder: (_) => const DashboardPage(),
  locked: (ref) =>
      ref.watch(dashboardControllerProvider.select((s) => s.editing)),
);

Orient orientOf(BuildContext context) =>
    isLandscape(context) ? Orient.landscape : Orient.portrait;

class DashboardPage extends ConsumerStatefulWidget {
  const DashboardPage({super.key});

  @override
  ConsumerState<DashboardPage> createState() => _DashboardPageState();
}

class _DashboardPageState extends ConsumerState<DashboardPage> {
  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final o = orientOf(context);
    SchedulerBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        ref.read(dashboardControllerProvider.notifier).ensureLoaded(o);
      }
    });
  }

  EditActions _actions(Orient o, String id) {
    final c = ref.read(dashboardControllerProvider.notifier);
    return EditActions(
      onRemove: () => c.remove(o, id),
      onChangeType: () => _changeType(o, id),
      onResize: (dc, dr) => c.resizeBy(o, id, dCols: dc, dRows: dr),
    );
  }

  Future<void> _changeType(Orient o, String id) async {
    final type = await pickKind(context);
    if (type != null) {
      await ref
          .read(dashboardControllerProvider.notifier)
          .changeType(o, id, type);
    }
  }

  Future<void> _add(Orient o) async {
    final type = await pickKind(context);
    if (type != null) {
      await ref.read(dashboardControllerProvider.notifier).add(o, type);
    }
  }

  @override
  Widget build(BuildContext context) {
    // Mantém a assinatura de métricas viva enquanto a página existe.
    ref.watch(metricsFeedProvider);
    final o = orientOf(context);
    final st = ref.watch(dashboardControllerProvider);
    final items = st.of(o);
    if (items == null) return const SizedBox.shrink();
    final c = ref.read(dashboardControllerProvider.notifier);
    final selected = items.any((i) => i.id == st.selectedId);
    return Column(
      children: [
        if (st.editing)
          EditToolbar(onAdd: () => _add(o), onDone: c.finishEditing),
        Expanded(
          child: DashboardGrid(
            orient: o,
            items: items,
            editing: st.editing,
            selectedId: st.selectedId,
          ),
        ),
        if (st.editing && selected)
          EditActionsBar(actions: _actions(o, st.selectedId!)),
      ],
    );
  }
}
