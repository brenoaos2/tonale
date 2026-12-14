import '../../layout/layout_model.dart';

/// Alvo de toque mínimo (dp) para qualquer controle interativo.
const double kDeckMinTouch = 48;

/// Botão do deck na horizontal: nunca menor que isto (dp).
const double kDeckMinButtonLandscape = 72;

/// Fonte mínima (sp).
const double kDeckMinFont = 14;

const double kDeckGap = 8;

/// Colunas e linhas visíveis do deck: 5x3 na horizontal, 3 colunas na vertical.
int deckCols(Orient o) => o == Orient.landscape ? 5 : 3;
const int kDeckLandscapeRows = 3;
const double kDeckPortraitCellH = 84;

/// Tipo dos botões criados pelo usuário (os de fábrica usam `deck.*`).
const String typeDeckAction = 'deck.action';

/// Chaves de `GridItem.config`.
const String cfgActionId = 'actionId';
const String cfgLabel = 'label';
const String cfgIcon = 'icon';
const String cfgKind = 'kind';
const String cfgItem = 'item';
const String cfgStep = 'step';

/// Quanto o botão sem estado fica aceso, e quanto se espera a confirmação do PC.
const Duration kFlashTime = Duration(milliseconds: 250);
const Duration kConfirmTime = Duration(seconds: 6);

/// `arg` de `run` que pede para fechar o app.
const String kCloseArg = 'close';

/// Passo, em pontos percentuais, dos botões de volume.
const int kVolumeStep = 5;

/// Kinds de ação do servidor.
class DeckKind {
  static const app = 'app';
  static const volume = 'volume';
  static const mute = 'mute';
  static const media = 'media';
  static const appVolume = 'appvolume';
  static const url = 'url';
  static const hotkey = 'hotkey';
  static const exec = 'exec';
  static const a11y = 'a11y';
  static const mic = 'mic';
  static const micMute = 'micmute';
  static const power = 'power';
}

/// Textos de aviso (PT-BR).
class DeckText {
  static const waitingApproval = 'aguardando aprovação no PC';
  static const rejected = 'recusado no PC';
  static const unavailable = 'indisponível neste momento';
  static const denied = 'ação não permitida';
  static const failed = 'falhou ao executar';
  static const noAnswer = 'o PC não respondeu';
  static const offline = 'sem conexão com o PC';
  static const missing = 'removido no PC';
  static const gridFull = 'Não há espaço no deck para mais botões.';
  static const createdPending =
      'Botão criado. Aprove a ação no PC para ele funcionar.';
}
