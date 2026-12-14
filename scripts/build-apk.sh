#!/usr/bin/env bash
# Gera o APK de release (assinado com a chave de debug) e o instala se houver
# um aparelho no adb. A página do servidor oferece o mesmo arquivo pela rede.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APK="$ROOT/app/build/app/outputs/flutter-apk/app-release.apk"

cd "$ROOT/app"
# Número crescente: o app instalado compara o seu com o do servidor.
BUILD="$(($(date +%s) / 60))"
flutter build apk --release --build-number="$BUILD"
echo "{\"build\":$BUILD}" > "$APK.json"
mkdir -p "$ROOT/dist"
cp "$APK" "$ROOT/dist/painel-pc.apk"
cp "$APK.json" "$ROOT/dist/painel-pc.apk.json"
echo "APK: $ROOT/dist/painel-pc.apk"

# Instalar é um extra: falhar aqui não invalida o APK gerado. Emuladores só
# recebem se escolhidos com ANDROID_SERIAL.
serial="${ANDROID_SERIAL:-}"
if [ -z "$serial" ] && command -v adb >/dev/null; then
  serial="$(adb devices | awk '$2 == "device" && $1 !~ /^emulator-/ { print $1; exit }')"
fi

if [ -z "$serial" ]; then
  echo "Nenhum celular no adb: instale pela rede (docs/instalar-apk.md)."
elif ! adb -s "$serial" install -r "$APK"; then
  echo "Falha ao instalar em $serial; o APK está em $ROOT/dist/painel-pc.apk." >&2
fi
