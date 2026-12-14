import 'package:material_ui/material_ui.dart';

import '../../protocol/messages.dart';
import 'deck_model.dart';
import 'deck_constants.dart';
import 'deck_validation.dart';

enum FormKind { url, hotkey, exec }

class _Spec {
  const _Spec(this.title, this.field, this.hint, this.item, this.param, this.icon);
  final String title;
  final String field;
  final String hint;
  final String item;
  final String param;
  final String icon;
}

const Map<FormKind, _Spec> _specs = {
  FormKind.url: _Spec('Abrir URL', 'Endereço', 'https://exemplo.com',
      DeckKind.url, 'url', 'link'),
  FormKind.hotkey: _Spec('Atalho de teclado', 'Atalho', 'ctrl+shift+m',
      DeckKind.hotkey, 'keys', 'keyboard'),
  FormKind.exec: _Spec('Executar comando', 'Comando', 'programa argumento',
      DeckKind.exec, 'cmd', 'terminal'),
};

String? _validate(FormKind k, String v) => switch (k) {
      FormKind.url => validateUrl(v),
      FormKind.hotkey => validateHotkey(v),
      FormKind.exec => validateCommand(v),
    };

String _defaultLabel(FormKind k, String v) => switch (k) {
      FormKind.url => Uri.parse(v).host,
      FormKind.hotkey => v.toLowerCase(),
      FormKind.exec => 'Comando',
    };

/// Formulário de parâmetros (URL, atalho, comando) com validação local.
class ActionForm extends StatefulWidget {
  const ActionForm({
    super.key,
    required this.kind,
    required this.onBack,
    required this.onDone,
    this.browsers = const [],
  });

  /// Navegadores do PC, para o formulário de URL.
  final List<CatalogItem> browsers;

  final FormKind kind;
  final VoidCallback onBack;
  final ValueChanged<PickedAction?> onDone;

  @override
  State<ActionForm> createState() => _ActionFormState();
}

class _ActionFormState extends State<ActionForm> {
  final _value = TextEditingController();
  final _label = TextEditingController();
  String? _valueError;
  String? _labelError;
  String _browser = '';

  String _clean(String raw) => switch (widget.kind) {
    FormKind.url => normalizeUrl(raw),
    FormKind.hotkey => raw.trim(),
    FormKind.exec => raw,
  };

  _Spec get _spec => _specs[widget.kind]!;

  @override
  void dispose() {
    _value.dispose();
    _label.dispose();
    super.dispose();
  }

  void _submit() {
    final v = _clean(_value.text);
    final ve = _validate(widget.kind, v);
    final le = validateLabel(_label.text);
    setState(() {
      _valueError = ve;
      _labelError = le;
    });
    if (ve != null || le != null) return;
    final name = _label.text.trim();
    final label = name.isEmpty ? _defaultLabel(widget.kind, v) : name;
    widget.onDone(PickedAction(
      item: _spec.item,
      kind: _spec.item,
      label: label,
      icon: _spec.icon,
      params: {
        _spec.param: v,
        'name': label,
        if (_browser.isNotEmpty) 'browser': _browser,
      },
    ));
  }

  @override
  Widget build(BuildContext context) => ListView(
        padding: const EdgeInsets.all(16),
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
              Text(_spec.title,
                  style: const TextStyle(fontSize: kDeckMinFont + 2)),
            ],
          ),
          const SizedBox(height: 8),
          TextField(
            controller: _value,
            autocorrect: false,
            keyboardType: widget.kind == FormKind.url
                ? TextInputType.url
                : TextInputType.text,
            decoration: InputDecoration(
              labelText: _spec.field,
              hintText: _spec.hint,
              errorText: _valueError,
              errorMaxLines: 3,
            ),
          ),
          if (widget.browsers.isNotEmpty) ..._browserField(),
          const SizedBox(height: 12),
          TextField(
            controller: _label,
            decoration: InputDecoration(
              labelText: 'Rótulo do botão (opcional)',
              errorText: _labelError,
            ),
          ),
          const SizedBox(height: 12),
          const Text(
            'Esta ação exigirá aprovação no PC antes de funcionar.',
            style: TextStyle(fontSize: kDeckMinFont),
          ),
          const SizedBox(height: 12),
          FilledButton(
            style: FilledButton.styleFrom(
              minimumSize: const Size(kDeckMinTouch, 52),
            ),
            onPressed: _submit,
            child: const Text('Criar botão'),
          ),
        ],
      );

  List<Widget> _browserField() => [
    const SizedBox(height: 12),
    DropdownButtonFormField<String>(
      initialValue: _browser,
      decoration: const InputDecoration(labelText: 'Navegador'),
      items: [
        const DropdownMenuItem(value: '', child: Text('Padrão do PC')),
        for (final b in widget.browsers)
          DropdownMenuItem(
            value: b.item.substring(b.item.indexOf(':') + 1),
            child: Text(b.label),
          ),
      ],
      onChanged: (v) => setState(() => _browser = v ?? ''),
    ),
  ];
}
