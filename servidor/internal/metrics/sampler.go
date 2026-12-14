package metrics

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/protocol"
)

// Limites de taxa por assinatura, em Hz.
const (
	MinHz = 0.5
	MaxHz = 5.0
	// DefaultHz vale para taxa inválida (NaN).
	DefaultHz = 1.0
)

type subscription struct {
	hz float64
	ch chan Snapshot // buffer 1; nunca é fechado
}

type loop struct {
	cancel context.CancelFunc
	done   chan struct{}
	hz     float64
}

// Sampler coleta métricas apenas enquanto há assinantes. Os canais devolvidos
// nunca são fechados: o consumidor lento perde o snapshot antigo, nunca bloqueia
// o amostrador. Cada tick aloca um Snapshot novo (cópia profunda por assinante).
type Sampler struct {
	cs  []Collector
	clk clock.Clock

	ctl sync.Mutex // serializa Subscribe/Unsubscribe (ciclo de vida do loop)
	cur *loop

	mu   sync.Mutex // protege subs
	subs map[string]*subscription

	busy atomic.Bool // coleta em voo; compartilhado entre loops para nunca sobrepor

	logMu   sync.Mutex
	lastLog map[string]time.Time
}

// NewSampler cria o amostrador. Nenhuma goroutine existe até a primeira assinatura.
func NewSampler(cs []Collector, clk clock.Clock) *Sampler {
	return &Sampler{cs: cs, clk: clk, subs: make(map[string]*subscription), lastLog: make(map[string]time.Time)}
}

func clampHz(hz float64) float64 {
	if math.IsNaN(hz) {
		return DefaultHz
	}
	return max(MinHz, min(hz, MaxHz))
}

// Subscribe assina com um id único (sessão+tópico). Reassinar o mesmo id apenas
// troca a taxa e devolve o mesmo canal.
func (s *Sampler) Subscribe(id string, hz float64) <-chan Snapshot {
	s.ctl.Lock()
	defer s.ctl.Unlock()
	s.mu.Lock()
	sub, ok := s.subs[id]
	if !ok {
		sub = &subscription{ch: make(chan Snapshot, 1)}
		s.subs[id] = sub
	}
	sub.hz = clampHz(hz)
	s.mu.Unlock()
	s.reconcile()
	return sub.ch
}

// Unsubscribe remove a assinatura. O canal não é fechado.
func (s *Sampler) Unsubscribe(id string) {
	s.ctl.Lock()
	defer s.ctl.Unlock()
	s.mu.Lock()
	delete(s.subs, id)
	s.mu.Unlock()
	s.reconcile()
}

// Subscribers devolve o número de assinaturas ativas.
func (s *Sampler) Subscribers() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs)
}

func (s *Sampler) effectiveHz() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best float64
	for _, sub := range s.subs {
		best = max(best, sub.hz)
	}
	return best
}

// reconcile (com ctl preso) ajusta o loop à taxa efetiva atual.
func (s *Sampler) reconcile() {
	hz := s.effectiveHz()
	if s.cur != nil && s.cur.hz == hz {
		return
	}
	s.stopLoop()
	if hz > 0 {
		s.startLoop(hz)
	}
}

func (s *Sampler) stopLoop() {
	if s.cur == nil {
		return
	}
	s.cur.cancel()
	<-s.cur.done // só espera o loop de ticks; a coleta em voo termina sozinha
	s.cur = nil
	if s.Subscribers() == 0 {
		s.releaseCollectors()
	}
}

func (s *Sampler) releaseCollectors() {
	for _, c := range s.cs {
		if r, ok := c.(Releaser); ok {
			r.Release()
		}
	}
}

func (s *Sampler) startLoop(hz float64) {
	ctx, cancel := context.WithCancel(context.Background())
	l := &loop{cancel: cancel, done: make(chan struct{}), hz: hz}
	// O ticker nasce aqui, antes da goroutine, para que tempo falso avance de forma determinística.
	tk := s.clk.NewTicker(time.Duration(float64(time.Second) / hz))
	s.cur = l
	go s.run(ctx, tk, l.done)
}

func (s *Sampler) run(ctx context.Context, tk clock.Ticker, done chan struct{}) {
	defer close(done)
	defer tk.Stop()
	s.tick(ctx) // primeira amostra imediata
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C():
			s.tick(ctx)
		}
	}
}

// tick dispara uma coleta, a menos que a anterior ainda esteja rodando. Nunca
// espera por ela: se o loop for cancelado, a coleta órfã termina sozinha e o
// resultado é descartado (ctx cancelado).
func (s *Sampler) tick(ctx context.Context) {
	if !s.busy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.busy.Store(false)
		s.collectOnce(ctx)
	}()
}

func (s *Sampler) collectOnce(ctx context.Context) {
	snap := &Snapshot{T: protocol.TopicMetrics, TS: s.clk.Now().UnixMilli()}
	failed := false
	for _, c := range s.cs {
		if !s.safeCollect(ctx, c, snap) {
			failed = true
		}
	}
	// Tick com falha não é publicado: zeros não podem passar por medida real.
	if failed || ctx.Err() != nil {
		return
	}
	s.publish(snap)
}

// safeCollect isola erro e pânico de um coletor e devolve false se houve falha.
func (s *Sampler) safeCollect(ctx context.Context, c Collector, snap *Snapshot) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			s.logFailure(c.Name(), r)
			ok = false
		}
	}()
	if err := c.Collect(ctx, snap); err != nil {
		if ctx.Err() == nil {
			s.logFailure(c.Name(), err)
		}
		return false
	}
	return true
}

const failLogEvery = 30 * time.Second

// logFailure registra a falha no máximo uma vez a cada 30 s por coletor.
func (s *Sampler) logFailure(name string, cause any) {
	now := s.clk.Now()
	s.logMu.Lock()
	last, seen := s.lastLog[name]
	due := !seen || now.Sub(last) >= failLogEvery
	if due {
		s.lastLog[name] = now
	}
	s.logMu.Unlock()
	if due {
		slog.Warn("coletor de métricas falhou", "collector", name, "cause", cause)
	}
}

func (s *Sampler) publish(snap *Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sub := range s.subs {
		deliver(sub.ch, cloneSnapshot(snap))
	}
}

// deliver nunca bloqueia: com o canal cheio, descarta o snapshot antigo.
func deliver(ch chan Snapshot, snap Snapshot) {
	for range 2 {
		select {
		case ch <- snap:
			return
		default:
		}
		select {
		case <-ch:
		default:
		}
	}
}

func cloneSnapshot(s *Snapshot) Snapshot {
	c := *s
	c.Top = append([]protocol.ProcUse(nil), s.Top...)
	if s.WSL != nil {
		w := *s.WSL // Top nunca é alterado depois de publicado
		c.WSL = &w
	}
	if s.Power != nil {
		p := *s.Power
		c.Power = &p
	}
	c.CPU.PerCore = append([]float64(nil), s.CPU.PerCore...)
	if s.CPU.TempC != nil {
		v := *s.CPU.TempC
		c.CPU.TempC = &v
	}
	if s.GPU != nil {
		g := *s.GPU
		c.GPU = &g
	}
	return c
}
