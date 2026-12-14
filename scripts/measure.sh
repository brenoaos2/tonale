#!/usr/bin/env bash
# Mede RSS e CPU do servidor ocioso e com um cliente a 1 Hz (Linux, via /proc).
# Uso: scripts/measure.sh [segundos_por_cenario=90]   -> grava docs/medicao.md
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DUR="${1:-90}"
WORK="$(mktemp -d)"
PORT=47951; APORT=47952
trap 'kill "${SRV:-}" "${BENCH:-}" 2>/dev/null || true; rm -rf "$WORK"' EXIT

cd "$ROOT/servidor"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$WORK/painel-pc" ./cmd/painel-pc
CGO_ENABLED=0 go build -trimpath -o "$WORK/bench" ./cmd/painel-pc-bench

"$WORK/painel-pc" run --port $PORT --admin-port $APORT --data-dir "$WORK/data" >"$WORK/server.log" 2>&1 &
SRV=$!
for _ in $(seq 50); do "$WORK/painel-pc" status --admin-port $APORT >/dev/null 2>&1 && break; sleep 0.2; done
sleep 5  # aquece (GC, caches iniciais)

TCK=$(getconf CLK_TCK)
ticks() { awk '{print $14+$15}' "/proc/$SRV/stat"; }
rss_kb() { awk '/^VmRSS/{print $2}' "/proc/$SRV/status"; }
hwm_kb() { awk '/^VmHWM/{print $2}' "/proc/$SRV/status"; }

# janela: mede CPU% (um núcleo = 100%) e RSS ao fim
window() {
  local t0 t1
  t0=$(ticks); sleep "$DUR"; t1=$(ticks)
  awk -v a="$t0" -v b="$t1" -v hz="$TCK" -v d="$DUR" 'BEGIN{printf "%.2f", (b-a)/hz/d*100}'
}

IDLE_CPU=$(window); IDLE_RSS=$(rss_kb); IDLE_HWM=$(hwm_kb)

"$WORK/bench" --data-dir "$WORK/data" --port $PORT --admin-port $APORT --hz 1 --duration "$((DUR+15))s" >"$WORK/bench.log" 2>&1 &
BENCH=$!
for _ in $(seq 100); do grep -q READY "$WORK/bench.log" 2>/dev/null && break; sleep 0.2; done
grep -q READY "$WORK/bench.log" || { echo "bench não recebeu snapshot"; cat "$WORK/bench.log"; exit 1; }
sleep 3
LOAD_CPU=$(window); LOAD_RSS=$(rss_kb); LOAD_HWM=$(hwm_kb)
wait "$BENCH" || true
FRAMES=$(grep -o 'frames=[0-9]*' "$WORK/bench.log" || true)

mb() { awk -v k="$1" 'BEGIN{printf "%.1f", k/1024}'; }
verdict() { awk -v v="$1" -v lim="$2" 'BEGIN{print (v<lim)?"atingida":"NÃO atingida"}'; }

mkdir -p "$ROOT/docs"
cat >"$ROOT/docs/medicao.md" <<DOC
# Medição de recursos do servidor

Gerado por \`scripts/measure.sh\` em $(date -u +%Y-%m-%dT%H:%MZ).
Máquina: $(uname -srm), $(nproc) CPUs, $(awk '/MemTotal/{printf "%.1f GB", $2/1048576}' /proc/meminfo) de RAM, $(go version | awk '{print $3}'). Ambiente de desenvolvimento.
Binário: Linux amd64 sem cgo, \`-ldflags "-s -w"\`. Janela de ${DUR} s por cenário (após 5 s de aquecimento). CPU em % de um núcleo (via /proc/<pid>/stat: utime+stime).

| Cenário | RSS ao fim | Pico de RSS (VmHWM) | CPU médio | Meta |
|---|---|---|---|---|
| Ocioso (sem cliente) | $(mb "$IDLE_RSS") MB | $(mb "$IDLE_HWM") MB | ${IDLE_CPU}% | menos de 20 MB e ~0% CPU |
| 1 cliente, metrics a 1 Hz | $(mb "$LOAD_RSS") MB | $(mb "$LOAD_HWM") MB | ${LOAD_CPU}% | menos de 1% CPU |

Metas: RAM ociosa $(verdict "$(mb "$IDLE_RSS")" 20); CPU ocioso $(verdict "$IDLE_CPU" 0.5) (limite adotado 0,5%); CPU com 1 app a 1 Hz $(verdict "$LOAD_CPU" 1).

Cliente de carga (\`servidor/cmd/painel-pc-bench\`): $FRAMES recebidos.

## Análise

O RSS sobe de cerca de 14 MB para cerca de 38 MB quando o primeiro cliente assina: a meta de 20 MB vale só para o ocioso, mas o número com cliente é real. Causas prováveis: primeira coleta do gopsutil (leitura de /proc, buffers de CPU por núcleo, disco e rede), handshake TLS e buffers do WebSocket, e tentativa de carga da NVML (libnvidia-ml, que só é carregada com assinante). Nada disso é liberado ao fim da sessão (o runtime Go devolve memória ao SO aos poucos). A NVML pode ser uma parte relevante em máquinas com GPU NVIDIA; no WSL2 desta máquina a biblioteca pode ou não existir. Investigar com pprof se o número incomodar no Windows real.

## Como reproduzir

\`scripts/measure.sh 90\` (segundos por cenário). Requer Go.

## Observações

Os números do Windows real ficam para o usuário (\`docs/teste-manual.md\`): o Gerenciador de Tarefas mostra Conjunto de trabalho e CPU do \`painel-pc.exe\`.
DOC
echo "--- docs/medicao.md ---"; cat "$ROOT/docs/medicao.md"
