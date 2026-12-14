import 'package:material_ui/material_ui.dart';

import 'dashboard_constants.dart';
import 'metric_widgets.dart';

/// Barra do topo no modo edição: adicionar e concluir.
class EditToolbar extends StatelessWidget {
  const EditToolbar({super.key, required this.onAdd, required this.onDone});

  final VoidCallback onAdd;
  final VoidCallback onDone;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: 8),
    child: Row(
      children: [
        const Expanded(
          child: Text(
            'Editando: segure e arraste um widget',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(fontSize: kMinFontSize),
          ),
        ),
        IconButton(
          tooltip: 'Adicionar widget',
          iconSize: 28,
          constraints: _minBox,
          onPressed: onAdd,
          icon: const Icon(Icons.add),
        ),
        FilledButton(
          style: FilledButton.styleFrom(
            minimumSize: const Size(kMinTouchTarget, kMinTouchTarget),
          ),
          onPressed: onDone,
          child: const Text('Concluir'),
        ),
      ],
    ),
  );
}

const BoxConstraints _minBox = BoxConstraints(
  minWidth: kMinTouchTarget,
  minHeight: kMinTouchTarget,
);

/// Ações sobre o widget selecionado.
class EditActions {
  const EditActions({
    required this.onRemove,
    required this.onChangeType,
    required this.onResize,
  });

  final VoidCallback onRemove;
  final VoidCallback onChangeType;

  /// (dCols, dRows)
  final void Function(int dCols, int dRows) onResize;
}

class EditActionsBar extends StatelessWidget {
  const EditActionsBar({super.key, required this.actions});

  final EditActions actions;

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          _btn('Remover widget', Icons.delete_outline, actions.onRemove),
          _btn('Trocar tipo', Icons.swap_horiz, actions.onChangeType),
          _btn(
            'Mais estreito',
            Icons.keyboard_arrow_left,
            () => actions.onResize(-1, 0),
          ),
          _btn(
            'Mais largo',
            Icons.keyboard_arrow_right,
            () => actions.onResize(1, 0),
          ),
          _btn(
            'Mais baixo',
            Icons.keyboard_arrow_up,
            () => actions.onResize(0, -1),
          ),
          _btn(
            'Mais alto',
            Icons.keyboard_arrow_down,
            () => actions.onResize(0, 1),
          ),
        ],
      ),
    );
  }

  Widget _btn(String tip, IconData icon, VoidCallback onTap) => IconButton(
    tooltip: tip,
    iconSize: 28,
    constraints: _minBox,
    onPressed: onTap,
    icon: Icon(icon),
  );
}

/// Pergunta o tipo de widget; nulo se o usuário desistir.
Future<String?> pickKind(BuildContext context) => showModalBottomSheet<String>(
  context: context,
  builder: (ctx) => SafeArea(
    child: ListView(
      shrinkWrap: true,
      children: [
        for (final k in dashboardKinds)
          ListTile(
            minTileHeight: kMinTouchTarget,
            title: Text(
              k.label,
              style: const TextStyle(fontSize: kMinFontSize + 2),
            ),
            onTap: () => Navigator.of(ctx).pop(k.type),
          ),
      ],
    ),
  ),
);
