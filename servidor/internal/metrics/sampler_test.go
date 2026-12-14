package metrics

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/goleak"

	"painelpc/servidor/internal/clock"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

type countCollector struct {
	calls    atomic.Int64
	released atomic.Int64
	block    chan struct{} // se não nil, bloqueia IGNORANDO o ctx até ser fechado
	started  chan struct{} // se não nil, sinaliza cada início
	failWith func(n int64) error
	panicAt  int64
}

func (c *countCollector) Name() string { return "count" }
func (c *countCollector) Collect(_ context.Context, s *Snapshot) error {
	n := c.calls.Add(1)
	if c.started != nil {
		select {
		case c.started <- struct{}{}:
		default:
		}
	}
	if c.block != nil {
		<-c.block
	}
	if c.panicAt == n {
		panic("coletor quebrou")
	}
	if c.failWith != nil {
		if err := c.failWith(n); err != nil {
			return err
		}
	}
	s.CPU.Usage = float64(n)
	s.CPU.PerCore = []float64{float64(n)}
	return nil
}
func (c *countCollector) Release() { c.released.Add(1) }

func recv(t *testing.T, ch <-chan Snapshot) Snapshot {
	t.Helper()
	select {
	case s := <-ch:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("timeout esperando snapshot")
		return Snapshot{}
	}
}

// waitCalls espera (com limite) o coletor chegar a n chamadas.
func waitCalls(t *testing.T, c *countCollector, n int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for c.calls.Load() < n {
		if time.Now().After(deadline) {
			t.Fatalf("esperava %d coletas, houve %d", n, c.calls.Load())
		}
		time.Sleep(time.Millisecond)
	}
}

// settle garante que publish em andamento terminou (publish segura mu).
func settle(s *Sampler) { s.mu.Lock(); s.mu.Unlock() } //nolint:staticcheck

func newTest() (*Sampler, *countCollector, *clock.Fake) {
	c := &countCollector{}
	clk := clock.NewFake(time.Unix(5000, 0))
	return NewSampler([]Collector{c}, clk), c, clk
}

func TestNoCollectionWithoutSubscribers(t *testing.T) {
	s, c, clk := newTest()
	clk.Advance(time.Minute)
	if c.calls.Load() != 0 || s.Subscribers() != 0 {
		t.Fatal("nao deveria coletar sem assinantes")
	}
}

func TestHzClamped(t *testing.T) {
	nan := func() float64 { var z float64; return z / z }()
	for in, want := range map[float64]float64{0.1: 0.5, 0: 0.5, -3: 0.5, 50: 5, 2: 2} {
		if got := clampHz(in); got != want {
			t.Errorf("clampHz(%v)=%v, quer %v", in, got, want)
		}
	}
	if got := clampHz(nan); got != DefaultHz {
		t.Errorf("NaN deveria virar %v, deu %v", DefaultHz, got)
	}
}

func TestTickerPeriodFollowsEffectiveRate(t *testing.T) {
	s, c, clk := newTest()
	ch := s.Subscribe("a", 1)
	recv(t, ch) // amostra imediata
	clk.Advance(999 * time.Millisecond)
	if c.calls.Load() != 1 {
		t.Fatal("coletou antes de 1 s")
	}
	clk.Advance(time.Millisecond)
	waitCalls(t, c, 2)
	recv(t, ch)

	// b a 4 Hz: loop reinicia com período 250 ms
	s.Subscribe("b", 4)
	waitCalls(t, c, 3) // amostra imediata do novo loop
	clk.Advance(250 * time.Millisecond)
	waitCalls(t, c, 4)
	if c.released.Load() != 0 {
		t.Fatal("Release nao pode ocorrer em mudanca de taxa")
	}

	// b sai: volta a 1 Hz, ainda com assinante, sem Release
	s.Unsubscribe("b")
	waitCalls(t, c, 5)
	clk.Advance(250 * time.Millisecond)
	if c.calls.Load() != 5 {
		t.Fatalf("periodo de 1 Hz esperado, calls=%d", c.calls.Load())
	}
	clk.Advance(750 * time.Millisecond)
	waitCalls(t, c, 6)
	if c.released.Load() != 0 {
		t.Fatal("Release com assinante restante")
	}
	s.Unsubscribe("a")
	if c.released.Load() != 1 {
		t.Fatalf("Release ao ficar sem assinantes: %d", c.released.Load())
	}
}

func TestStopsWhenLastUnsubscribes(t *testing.T) {
	s, c, clk := newTest()
	recv(t, s.Subscribe("a", 1))
	s.Unsubscribe("a")
	if s.Subscribers() != 0 {
		t.Fatal("assinante restante")
	}
	before := c.calls.Load()
	clk.Advance(10 * time.Second)
	if c.calls.Load() != before {
		t.Fatal("continuou coletando")
	}
	goleak.VerifyNone(t)
}

func TestTickDeliversFreshSnapshots(t *testing.T) {
	s, _, clk := newTest()
	ch := s.Subscribe("a", 1)
	defer s.Unsubscribe("a")
	first := recv(t, ch)
	clk.Advance(time.Second)
	second := recv(t, ch)
	if second.TS <= first.TS || second.T != "metrics" {
		t.Fatalf("ts %d -> %d t=%q", first.TS, second.TS, second.T)
	}
	first.CPU.PerCore[0] = 999
	clk.Advance(time.Second)
	if third := recv(t, ch); third.CPU.PerCore[0] == 999 {
		t.Fatal("snapshots compartilham PerCore")
	}
}

func TestSubscribersGetIndependentCopies(t *testing.T) {
	s, _, _ := newTest()
	a := s.Subscribe("a", 1)
	b := s.Subscribe("b", 1)
	defer s.Unsubscribe("a")
	defer s.Unsubscribe("b")
	sa, sb := recv(t, a), recv(t, b)
	sa.CPU.PerCore[0] = -1
	if sb.CPU.PerCore[0] == -1 {
		t.Fatal("copia rasa entre assinantes")
	}
}

func TestSlowConsumerDoesNotBlock(t *testing.T) {
	s, c, clk := newTest()
	slow := s.Subscribe("slow", 1)
	probe := s.Subscribe("probe", 1)
	defer s.Unsubscribe("slow")
	defer s.Unsubscribe("probe")
	recv(t, probe)
	for i := 1; i <= 5; i++ {
		clk.Advance(time.Second)
		waitCalls(t, c, int64(i+1))
		recv(t, probe)
		settle(s)
	}
	got := recv(t, slow)
	if want := time.Unix(5000, 0).Add(5 * time.Second).UnixMilli(); got.TS != want {
		t.Fatalf("slow deveria ter so o ultimo: ts=%d quer %d", got.TS, want)
	}
	if len(slow) != 0 {
		t.Fatal("canal deveria ter 1 item no maximo")
	}
}

func TestResubscribeSameIDReplacesWithoutLeak(t *testing.T) {
	s, _, _ := newTest()
	c1 := s.Subscribe("x", 1)
	c2 := s.Subscribe("x", 3)
	if c1 != c2 || s.Subscribers() != 1 || s.effectiveHz() != 3 {
		t.Fatalf("reassinar deveria substituir: subs=%d hz=%v", s.Subscribers(), s.effectiveHz())
	}
	s.Unsubscribe("x")
	goleak.VerifyNone(t)
}

func TestSkipsTickWhileCollectionRuns(t *testing.T) {
	c := &countCollector{started: make(chan struct{}, 10), block: make(chan struct{})}
	clk := clock.NewFake(time.Unix(5000, 0))
	s := NewSampler([]Collector{c}, clk)
	ch := s.Subscribe("a", 1)
	<-c.started
	for i := 0; i < 3; i++ {
		clk.Advance(time.Second)
	}
	if n := c.calls.Load(); n != 1 {
		t.Fatalf("coletas sobrepostas: %d", n)
	}
	close(c.block)
	recv(t, ch)
	s.Unsubscribe("a")
}

// Coletor que IGNORA o ctx e fica preso: Subscribe/Unsubscribe não podem travar,
// nem para outras sessões, e a coleta órfã não sobrepõe nem publica depois.
func TestBlockedCollectorIgnoringCtxNeverBlocksSampler(t *testing.T) {
	c := &countCollector{started: make(chan struct{}, 10), block: make(chan struct{})}
	clk := clock.NewFake(time.Unix(5000, 0))
	s := NewSampler([]Collector{c}, clk)
	s.Subscribe("a", 1)
	<-c.started

	finished := make(chan struct{})
	go func() {
		s.Subscribe("b", 4) // troca de taxa: reinicia o loop
		s.Unsubscribe("b")
		s.Unsubscribe("a") // zero assinantes
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("Subscribe/Unsubscribe travou por coletor preso")
	}
	ch := s.Subscribe("c", 1) // nova sessão com a coleta órfã ainda presa
	if c.calls.Load() != 1 {
		t.Fatal("nao pode sobrepor a coleta órfã")
	}
	close(c.block)
	// a coleta órfã é descartada; a seguinte entrega normalmente
	for s.busy.Load() {
		time.Sleep(time.Millisecond)
	}
	clk.Advance(time.Second)
	recv(t, ch)
	s.Unsubscribe("c")
}

func TestCollectorPanicAndErrorAreIsolated(t *testing.T) {
	bad := &countCollector{panicAt: 1}
	good := &countCollector{}
	clk := clock.NewFake(time.Unix(5000, 0))
	s := NewSampler([]Collector{bad, good}, clk)
	ch := s.Subscribe("a", 1)
	defer s.Unsubscribe("a")
	waitCalls(t, good, 1) // o outro coletor ainda roda no tick com pânico
	select {
	case <-ch:
		t.Fatal("tick com falha nao deve ser publicado (zeros parecem medida)")
	default:
	}
	clk.Advance(time.Second)
	got := recv(t, ch) // sampler sobreviveu, próximo tick bom
	if got.CPU.Usage != 2 {
		t.Fatalf("dado de coletor bom contaminado: %v", got.CPU.Usage)
	}

	errc := &countCollector{failWith: func(int64) error { return errors.New("x") }}
	s2 := NewSampler([]Collector{errc}, clk)
	ch2 := s2.Subscribe("b", 1)
	defer s2.Unsubscribe("b")
	waitCalls(t, errc, 1)
	select {
	case <-ch2:
		t.Fatal("erro de coletor nao deve publicar")
	default:
	}
}

func advanceUntil(clk *clock.Fake, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		default:
			clk.Advance(200 * time.Millisecond)
			time.Sleep(time.Millisecond)
		}
	}
}

func churn(s *Sampler, id string) {
	for i := 0; i < 50; i++ {
		ch := s.Subscribe(id, float64(1+i%5))
		select {
		case <-ch:
		default:
		}
		_ = s.Subscribers()
		if i%3 == 0 {
			s.Unsubscribe(id)
		}
	}
	s.Unsubscribe(id)
}

func TestConcurrentSubscribeUnsubscribePublish(t *testing.T) {
	s, _, clk := newTest()
	stop := make(chan struct{})
	var ticks, wg sync.WaitGroup
	ticks.Add(1)
	go func() { defer ticks.Done(); advanceUntil(clk, stop) }()
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id string) { defer wg.Done(); churn(s, id) }(string(rune('a' + g)))
	}
	wg.Wait()
	close(stop)
	ticks.Wait()
	if s.Subscribers() != 0 {
		t.Fatal("assinantes restantes")
	}
}
