/// Validação local dos parâmetros; espelha a gramática do servidor
/// (`ValidateURL`, `ParseHotkey`) para o app nunca recusar o que o PC aceita.
library;

const int kMaxValueLen = 512;
const int kMaxNameLen = 64;
const int _maxHotkeyParts = 5;

const Set<String> _mods = {'ctrl', 'shift', 'alt', 'win'};

final Set<String> _namedKeys = {
  'left', 'up', 'right', 'down', 'enter', 'esc', 'tab', 'space', 'backspace',
  'delete', 'insert', 'home', 'end', 'pageup', 'pagedown',
};

bool _isLetterOrDigit(String s) => RegExp(r'^[a-z0-9]$').hasMatch(s);

bool _isFunctionKey(String s) {
  final m = RegExp(r'^f([0-9]{1,2})$').firstMatch(s);
  if (m == null) return false;
  final n = int.parse(m.group(1)!);
  return n >= 1 && n <= 24 && m.group(1)![0] != '0';
}

bool _isKey(String s) =>
    _isLetterOrDigit(s) || _isFunctionKey(s) || _namedKeys.contains(s);

/// Texto de erro em PT-BR, ou null se válido.
String? validateUrl(String raw) {
  const bad = 'Informe um endereço http:// ou https:// completo.';
  if (raw.isEmpty || raw != raw.trim() || raw.length > kMaxValueLen) return bad;
  final u = Uri.tryParse(raw);
  if (u == null || u.host.isEmpty) return bad;
  final s = u.scheme.toLowerCase();
  return s == 'http' || s == 'https' ? null : bad;
}

/// Completa `https://` e passa esquema e host para minúsculas. O resto do
/// endereço é mantido: nele maiúsculas fazem diferença (ids de vídeos etc.).
String normalizeUrl(String raw) {
  final v = raw.trim();
  if (v.isEmpty) return v;
  final full = v.contains('://') ? v : 'https://$v';
  return Uri.tryParse(full)?.toString() ?? full;
}

/// Atalho no formato `ctrl+shift+m`.
String? validateHotkey(String raw) {
  const bad = 'Use o formato ctrl+shift+m (modificadores ctrl, shift, alt, win; '
      'tecla: letra, dígito, F1-F24, setas...).';
  final parts = raw.toLowerCase().split('+');
  if (parts.length > _maxHotkeyParts || !_isKey(parts.last)) return bad;
  final mods = parts.sublist(0, parts.length - 1);
  final unique = mods.toSet();
  final ok = unique.length == mods.length && unique.every(_mods.contains);
  return ok ? null : bad;
}

/// Comando livre: só confere tamanho; o servidor valida o argv.
String? validateCommand(String raw) {
  if (raw.trim().isEmpty) return 'Informe o comando.';
  return raw.length > kMaxValueLen ? 'Comando longo demais.' : null;
}

String? validateLabel(String raw) =>
    raw.runes.length > kMaxNameLen ? 'Rótulo longo demais (máx. $kMaxNameLen).' : null;

/// Mensagens de erro de criação em PT-BR.
String createErrorText(String? serverMsg) {
  final m = (serverMsg ?? '').toLowerCase();
  if (m.contains('limite de ações')) {
    return 'Limite de botões atingido neste aparelho. Remova algum botão.';
  }
  if (m.contains('limite de pendências')) {
    return 'Há aprovações demais pendentes no PC. Aprove ou recuse antes.';
  }
  if (m.contains('inválid')) return 'Texto inválido para esta ação.';
  if (m.contains('não permitido')) return 'Este item não é permitido.';
  return 'Não foi possível criar o botão. Verifique os dados e o PC.';
}
