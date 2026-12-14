package actions

import (
	"context"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/protocol"
)

// StatePollInterval é o período da consulta de estado dos botões do deck.
const StatePollInterval = time.Second

// SetClock troca o relógio da consulta periódica (testes). Chame antes de
// qualquer WatchStates.
func (s *Service) SetClock(c clock.Clock) {
	s.watch.mu.Lock()
	s.watch.clk = c
	s.watch.mu.Unlock()
}

// watcher mantém no máximo uma goroutine de consulta, viva só enquanto há
// assinantes do deck.
type watcher struct {
	mu   sync.Mutex
	clk  clock.Clock
	subs map[*stateSub]struct{}
	stop context.CancelFunc // da goroutine de consulta; nil = parada
	done chan struct{}
	poke chan struct{} // pede um ciclo já (após executar uma ação)
	// cycles conta ciclos de consulta concluídos (entrega inclusa); os testes
	// o usam para sincronizar.
	cycles atomic.Int64
}

type stateSub struct {
	device string
	ch     chan map[string]protocol.State
	last   map[string]protocol.State
	closed bool
}

// WatchStates assina as mudanças de estado das ações do aparelho. O canal
// recebe só deltas e fecha quando ctx termina. Só há consulta (e goroutine)
// enquanto existir ao menos uma assinatura ativa.
func (s *Service) WatchStates(ctx context.Context, deviceID string) <-chan map[string]protocol.State {
	sub := &stateSub{device: deviceID, ch: make(chan map[string]protocol.State, 1)}
	sub.last = s.States(deviceID)
	w := &s.watch
	w.mu.Lock()
	if w.subs == nil {
		w.subs = map[*stateSub]struct{}{}
	}
	w.subs[sub] = struct{}{}
	if w.stop == nil {
		s.startPoll()
	}
	w.mu.Unlock()
	go func() {
		<-ctx.Done()
		s.unwatch(sub)
	}()
	return sub.ch
}

// startPoll exige w.mu tomado. O ticker nasce aqui, síncrono.
func (s *Service) startPoll() {
	w := &s.watch
	ctx, cancel := context.WithCancel(context.Background())
	w.stop = cancel
	done := make(chan struct{})
	w.done = done
	tk := w.clk.NewTicker(StatePollInterval)
	poke := make(chan struct{}, 1)
	w.poke = poke
	go func() {
		defer close(done)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C():
				s.pollOnce()
			case <-poke:
				s.pollOnce()
			}
		}
	}()
}

// pokeWatchers adianta o próximo ciclo, sem bloquear quem executou a ação.
func (s *Service) pokeWatchers() {
	if s.refresh != nil {
		s.refresh()
	}
	w := &s.watch
	w.mu.Lock()
	defer w.mu.Unlock()
	select {
	case w.poke <- struct{}{}:
	default:
	}
}

func (s *Service) unwatch(sub *stateSub) {
	w := &s.watch
	w.mu.Lock()
	sub.closed = true
	delete(w.subs, sub)
	close(sub.ch)
	var done chan struct{}
	if len(w.subs) == 0 && w.stop != nil {
		w.stop()
		done = w.done
		w.stop, w.done = nil, nil
	}
	w.mu.Unlock()
	if done != nil {
		<-done
	}
}

// pollOnce consulta cada aparelho assinado uma vez e entrega deltas.
func (s *Service) pollOnce() {
	w := &s.watch
	w.mu.Lock()
	devices := map[string]map[string]protocol.State{}
	for sub := range w.subs {
		devices[sub.device] = nil
	}
	w.mu.Unlock()
	for d := range devices {
		devices[d] = s.States(d)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	defer w.cycles.Add(1)
	for sub := range w.subs {
		if !sub.closed {
			sub.deliver(devices[sub.device])
		}
	}
}

// deliver envia o delta sem bloquear; se o canal estiver cheio, o baseline
// não avança e a mudança volta no próximo ciclo.
func (sub *stateSub) deliver(cur map[string]protocol.State) {
	delta := diffStates(sub.last, cur)
	if len(delta) == 0 {
		return
	}
	select {
	case sub.ch <- delta:
		sub.last = cur
	default:
	}
}

// diffStates devolve as ações novas ou alteradas em cur. Ações removidas
// não geram delta (o app as descarta ao recarregar o deck).
func diffStates(last, cur map[string]protocol.State) map[string]protocol.State {
	delta := map[string]protocol.State{}
	for id, st := range cur {
		if old, ok := last[id]; !ok || !sameState(old, st) {
			delta[id] = st
		}
	}
	return delta
}

func sameState(a, b protocol.State) bool { return reflect.DeepEqual(a, b) }
