/// Espera entre tentativas de reconexão: cresce e para em 30 s.
const Duration maxBackoff = Duration(seconds: 30);

Duration nextDelay(int attempt) {
  if (attempt < 0) attempt = 0;
  // 1 s, 2 s, 4 s, 8 s, 16 s, 30 s... (o deslocamento é limitado para não estourar)
  final seconds = 1 << (attempt > 5 ? 5 : attempt);
  final delay = Duration(seconds: seconds);
  return delay > maxBackoff ? maxBackoff : delay;
}
