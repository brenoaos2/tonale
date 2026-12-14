package actions

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/goleak"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/protocol"
)

// liveExe é um executor cujo estado muda durante o teste e conta consultas.
type liveExe struct {
	mu     sync.Mutex
	active bool
	calls  atomic.Int32
}

func (l *liveExe) Kind() string { return KindApp }
func (l *liveExe) Run(context.Context, Action, *float64, bool) error {
	return nil
}
func (l *liveExe) State(Action) (protocol.State, bool) {
	l.calls.Add(1)
	l.mu.Lock()
	defer l.mu.Unlock()
	return protocol.State{Active: l.active}, true
}
func (l *liveExe) set(v bool) { l.mu.Lock(); l.active = v; l.mu.Unlock() }

type countClock struct {
	*clock.Fake
	tickers atomic.Int32
}

func (c *countClock) NewTicker(d time.Duration) clock.Ticker {
	c.tickers.Add(1)
	return c.Fake.NewTicker(d)
}

type wrig struct {
	svc *Service
	exe *liveExe
	clk *countClock
}

func newWrig(t *testing.T) *wrig {
	t.Helper()
	reg, err := NewFileRegistry(filepath.Join(t.TempDir(), "a.json"))
	if err != nil {
		t.Fatal(err)
	}
	exe := &liveExe{}
	clk := &countClock{Fake: clock.NewFake(time.Unix(1_000_000, 0))}
	svc := NewService(reg, baseCat(), []Executor{exe}, NewApprovals(reg))
	svc.SetClock(clk)
	return &wrig{svc: svc, exe: exe, clk: clk}
}

func (w *wrig) create(t *testing.T, device string) string {
	t.Helper()
	id, _, err := w.svc.Create(device, "app:fx", nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// tick avança um período e espera o ciclo de poll terminar, entrega inclusa.
func (w *wrig) tick(t *testing.T) {
	t.Helper()
	before := w.svc.watch.cycles.Load()
	w.clk.Advance(StatePollInterval)
	deadline := time.Now().Add(3 * time.Second)
	for w.svc.watch.cycles.Load() <= before {
		if time.Now().After(deadline) {
			t.Fatal("ciclo de consulta não concluiu")
		}
		time.Sleep(time.Millisecond)
	}
}

// recvClosed espera o fechamento do canal, falhando em vez de travar.
func recvClosed(t *testing.T, ch <-chan map[string]protocol.State) {
	t.Helper()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("esperava canal fechado")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canal não fechou")
	}
}

func wantDelta(t *testing.T, ch <-chan map[string]protocol.State) map[string]protocol.State {
	t.Helper()
	select {
	case d, ok := <-ch:
		if !ok {
			t.Fatal("canal fechado")
		}
		return d
	case <-time.After(3 * time.Second):
		t.Fatal("sem delta")
	}
	return nil
}

func wantQuiet(t *testing.T, ch <-chan map[string]protocol.State) {
	t.Helper()
	select {
	case d := <-ch:
		t.Fatalf("delta inesperado: %v", d)
	default:
	}
}

func TestNoPollingWithoutDeckSubscribers(t *testing.T) {
	defer goleak.VerifyNone(t)
	w := newWrig(t)
	w.create(t, "d1")
	w.clk.Advance(10 * StatePollInterval)
	if w.clk.tickers.Load() != 0 || w.exe.calls.Load() != 0 {
		t.Fatalf("polling sem assinante: tickers=%d calls=%d", w.clk.tickers.Load(), w.exe.calls.Load())
	}
}

func TestOnlyChangesAreSent(t *testing.T) {
	defer goleak.VerifyNone(t)
	w := newWrig(t)
	id := w.create(t, "d1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := w.svc.WatchStates(ctx, "d1")
	w.tick(t)
	wantQuiet(t, ch)
	w.exe.set(true)
	w.tick(t)
	d := wantDelta(t, ch)
	if len(d) != 1 || !d[id].Active {
		t.Fatalf("delta: %v", d)
	}
	w.tick(t)
	wantQuiet(t, ch)
}

func TestStopsWhenLastDeckUnsubscribes(t *testing.T) {
	defer goleak.VerifyNone(t)
	w := newWrig(t)
	w.create(t, "d1")
	c1, cancel1 := context.WithCancel(context.Background())
	c2, cancel2 := context.WithCancel(context.Background())
	ch1 := w.svc.WatchStates(c1, "d1")
	ch2 := w.svc.WatchStates(c2, "d1")
	if w.clk.tickers.Load() != 1 {
		t.Fatalf("um ticker para todos os assinantes, veio %d", w.clk.tickers.Load())
	}
	cancel1()
	<-ch1     // fechado
	w.tick(t) // ainda consulta: sobrou um assinante
	cancel2()
	recvClosed(t, ch2)
	goleak.VerifyNone(t) // nenhuma goroutine sem assinante
	calls := w.exe.calls.Load()
	w.clk.Advance(5 * StatePollInterval)
	if w.exe.calls.Load() != calls {
		t.Fatal("consultou sem assinante")
	}
}

func TestSnapshotIsNotRepeatedAsDelta(t *testing.T) {
	defer goleak.VerifyNone(t)
	w := newWrig(t)
	id := w.create(t, "d1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := w.svc.WatchStates(ctx, "d1")
	if full := w.svc.States("d1"); len(full) != 1 || full[id].Active {
		t.Fatalf("snapshot: %v", full)
	}
	w.tick(t)
	wantQuiet(t, ch) // o snapshot completo não vira delta
}

func TestWatchNeverCrossesDevices(t *testing.T) {
	defer goleak.VerifyNone(t)
	w := newWrig(t)
	w.create(t, "d1")
	w.create(t, "d2")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch1 := w.svc.WatchStates(ctx, "d1")
	ch2 := w.svc.WatchStates(ctx, "d2")
	w.exe.set(true) // muda as duas; cada canal só vê a própria
	w.tick(t)
	d1, d2 := wantDelta(t, ch1), wantDelta(t, ch2)
	if len(d1) != 1 || len(d2) != 1 {
		t.Fatalf("d1=%v d2=%v", d1, d2)
	}
	for id := range d1 {
		if _, dup := d2[id]; dup {
			t.Fatal("estado vazou entre aparelhos")
		}
	}
}
