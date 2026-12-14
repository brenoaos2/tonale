#!/usr/bin/env bash
# Compila o servidor para Linux e Windows (amd64, sem cgo) em dist/.
# O binário do Windows usa -H=windowsgui (sem janela de console; o log vai para
# %AppData%\painel-pc\painel-pc.log). Use `go run ./cmd/painel-pc run` no dev.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="$ROOT/dist"
mkdir -p "$OUT"
cd "$ROOT/servidor"
export CGO_ENABLED=0 GOARCH=amd64

GOOS=linux go build -trimpath -ldflags "-s -w" -o "$OUT/painel-pc-linux-amd64" ./cmd/painel-pc
GOOS=windows go build -trimpath -ldflags "-s -w -H=windowsgui" -o "$OUT/painel-pc-windows-amd64.exe" ./cmd/painel-pc
GOOS=linux go build -trimpath -ldflags "-s -w" -o "$OUT/painel-pc-bench-linux-amd64" ./cmd/painel-pc-bench

# APK ao lado do binário (o servidor o encontra como <pasta do binário>/painel-pc.apk)
APK="$ROOT/app/build/app/outputs/flutter-apk/app-release.apk"
[ -f "$APK" ] && cp "$APK" "$OUT/painel-pc.apk"
[ -f "$APK.json" ] && cp "$APK.json" "$OUT/painel-pc.apk.json"

ls -l "$OUT"
