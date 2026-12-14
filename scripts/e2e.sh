#!/usr/bin/env bash
# Teste ponta a ponta: servidor Go real (coletores falsos) + conexão do app.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="$(mktemp -d)/painel-pc-e2e"
trap 'rm -rf "$(dirname "$BIN")"' EXIT

(cd "$ROOT/servidor" && CGO_ENABLED=0 go build -o "$BIN" ./cmd/painel-pc-e2e)
cd "$ROOT/app"
PAINELPC_E2E_SERVER="$BIN" flutter test test/e2e/server_e2e_test.dart
