package metrics

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/protocol"
)

const (
	nvmlBackoffMin = time.Second
	nvmlBackoffMax = 60 * time.Second
)

// NVMLAPI abstrai a biblioteca NVML da NVIDIA (GPU 0).
type NVMLAPI interface {
	Init() error
	Utilization() (gpuPct uint32, err error)
	Memory() (used, total uint64, err error)
	Temperature() (uint32, error)
	Shutdown()
}

// Releaser é implementado por coletores que seguram recursos enquanto há
// assinantes; o Sampler chama Release ao ficar sem assinantes.
type Releaser interface{ Release() }

type nvidiaCollector struct {
	api NVMLAPI
	clk clock.Clock

	mu      sync.Mutex
	relReq  atomic.Bool // Release pedido enquanto uma coleta segurava mu
	ready   bool
	nextTry time.Time
	backoff time.Duration
}

// NewNvidiaCollector cria o coletor de GPU. A NVML só é inicializada na primeira
// coleta (ou seja, com assinante). Falha de init ou leitura deixa GPU = nil e agenda
// nova tentativa com backoff exponencial (teto de 60 s), contado pelo Clock.
func NewNvidiaCollector(api NVMLAPI, clk clock.Clock) Collector {
	return &nvidiaCollector{api: api, clk: clk, backoff: nvmlBackoffMin}
}

func (n *nvidiaCollector) Name() string { return "nvidia" }

func (n *nvidiaCollector) Collect(ctx context.Context, s *Snapshot) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.relReq.Store(false) // nova sessão de coleta
	defer n.applyRelease()
	s.GPU = nil
	if ctx.Err() != nil || (!n.ready && !n.tryInit()) {
		return nil
	}
	g, err := n.read(ctx)
	if err != nil {
		n.api.Shutdown()
		n.ready = false
		n.fail()
		return nil
	}
	n.backoff = nvmlBackoffMin
	s.GPU = g
	return nil
}

// tryInit respeita o backoff e devolve true se a NVML ficou pronta.
func (n *nvidiaCollector) tryInit() bool {
	if n.clk.Now().Before(n.nextTry) {
		return false
	}
	if err := n.api.Init(); err != nil {
		n.fail()
		return false
	}
	n.ready = true
	return true
}

func (n *nvidiaCollector) fail() {
	n.nextTry = n.clk.Now().Add(n.backoff)
	n.backoff = min(n.backoff*2, nvmlBackoffMax)
}

func (n *nvidiaCollector) read(ctx context.Context) (*protocol.GPU, error) {
	pct, err := n.api.Utilization()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	used, total, err := n.api.Memory()
	if err != nil {
		return nil, err
	}
	temp, err := n.api.Temperature()
	if err != nil {
		return nil, err
	}
	return &protocol.GPU{Usage: float64(pct), VRAMUsedB: used, VRAMTotalB: total, TempC: float64(temp)}, nil
}

// Release libera a NVML (idempotente) sem nunca bloquear: se uma coleta está em
// voo (possivelmente presa na NVML), ela libera ao terminar. A próxima coleta
// reinicializa.
func (n *nvidiaCollector) Release() {
	n.relReq.Store(true)
	if n.mu.TryLock() {
		defer n.mu.Unlock()
		n.applyRelease()
	}
}

// applyRelease (com mu preso) executa um Release pendente.
func (n *nvidiaCollector) applyRelease() {
	if !n.relReq.Swap(false) {
		return
	}
	if n.ready {
		n.api.Shutdown()
		n.ready = false
	}
	n.nextTry, n.backoff = time.Time{}, nvmlBackoffMin
}
