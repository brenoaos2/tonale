// Package clock abstrai o tempo para que testes não dependam do relógio real.
package clock

import (
	"sync"
	"time"
)

// Ticker é um ticker abstrato.
type Ticker interface {
	C() <-chan time.Time
	Stop()
}

// Clock é a fonte de tempo injetada nos componentes do servidor.
type Clock interface {
	Now() time.Time
	NewTicker(d time.Duration) Ticker
	After(d time.Duration) <-chan time.Time
}

// Real usa o relógio do sistema.
type Real struct{}

type realTicker struct{ t *time.Ticker }

func (r realTicker) C() <-chan time.Time { return r.t.C }
func (r realTicker) Stop()               { r.t.Stop() }

func (Real) Now() time.Time                         { return time.Now() }
func (Real) NewTicker(d time.Duration) Ticker       { return realTicker{time.NewTicker(d)} }
func (Real) After(d time.Duration) <-chan time.Time { return time.After(d) }

// Fake é um relógio manual: o tempo só anda com Advance. Seguro para uso concorrente.
type Fake struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	due     time.Time
	period  time.Duration // 0 = disparo único
	ch      chan time.Time
	stopped bool
}

// NewFake cria um relógio falso começando em start.
func NewFake(start time.Time) *Fake { return &Fake{now: start} }

func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *Fake) After(d time.Duration) <-chan time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := &fakeTimer{due: f.now.Add(d), ch: make(chan time.Time, 1)}
	if d <= 0 {
		t.ch <- f.now
		return t.ch
	}
	f.timers = append(f.timers, t)
	return t.ch
}

type fakeTicker struct {
	f *Fake
	t *fakeTimer
}

func (k fakeTicker) C() <-chan time.Time { return k.t.ch }
func (k fakeTicker) Stop() {
	k.f.mu.Lock()
	defer k.f.mu.Unlock()
	k.t.stopped = true
}

func (f *Fake) NewTicker(d time.Duration) Ticker {
	if d <= 0 {
		panic("clock: período do ticker deve ser positivo")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	t := &fakeTimer{due: f.now.Add(d), period: d, ch: make(chan time.Time, 1)}
	f.timers = append(f.timers, t)
	return fakeTicker{f, t}
}

// Advance avança o tempo e dispara, em ordem, tudo que venceu.
// Ticks que encontram o canal cheio são descartados, como no time.Ticker.
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	target := f.now.Add(d)
	for {
		t := f.nextDue(target)
		if t == nil {
			break
		}
		f.now = t.due
		f.fire(t)
	}
	f.now = target
}

func (f *Fake) nextDue(target time.Time) *fakeTimer {
	var best *fakeTimer
	live := f.timers[:0]
	for _, t := range f.timers {
		if t.stopped {
			continue
		}
		live = append(live, t)
		if !t.due.After(target) && (best == nil || t.due.Before(best.due)) {
			best = t
		}
	}
	f.timers = live
	return best
}

func (f *Fake) fire(t *fakeTimer) {
	select {
	case t.ch <- t.due:
	default:
	}
	if t.period > 0 {
		t.due = t.due.Add(t.period)
		return
	}
	t.stopped = true
}
