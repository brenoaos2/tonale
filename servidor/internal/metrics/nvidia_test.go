package metrics

import (
	"context"
	"errors"
	"testing"
	"time"

	"painelpc/servidor/internal/clock"
)

type fakeNVML struct {
	initErr   error
	readErr   error
	inits     int
	shutdowns int
	live      bool
}

func (f *fakeNVML) Init() error {
	f.inits++
	if f.initErr != nil {
		return f.initErr
	}
	f.live = true
	return nil
}
func (f *fakeNVML) Utilization() (uint32, error) { return 42, f.readErr }
func (f *fakeNVML) Memory() (uint64, uint64, error) {
	return 2 << 30, 8 << 30, f.readErr
}
func (f *fakeNVML) Temperature() (uint32, error) { return 66, f.readErr }
func (f *fakeNVML) Shutdown()                    { f.shutdowns++; f.live = false }

var t0 = time.Unix(2000, 0)

func TestNvidiaFillsSnapshot(t *testing.T) {
	f := &fakeNVML{}
	c := NewNvidiaCollector(f, clock.NewFake(t0))
	var s Snapshot
	if err := c.Collect(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	if s.GPU == nil || s.GPU.Usage != 42 || s.GPU.VRAMUsedB != 2<<30 || s.GPU.VRAMTotalB != 8<<30 || s.GPU.TempC != 66 {
		t.Fatalf("GPU errada: %+v", s.GPU)
	}
}

func TestNvidiaAbsentYieldsNilGPU(t *testing.T) {
	f := &fakeNVML{initErr: errors.New("sem biblioteca")}
	c := NewNvidiaCollector(f, clock.NewFake(t0))
	var snap Snapshot
	if err := c.Collect(context.Background(), &snap); err != nil || snap.GPU != nil {
		t.Fatalf("esperava GPU nil sem erro: %v %v", snap.GPU, err)
	}
}

func TestNvidiaErrorMidStreamYieldsNil(t *testing.T) {
	f := &fakeNVML{}
	clk := clock.NewFake(t0)
	c := NewNvidiaCollector(f, clk)
	var s Snapshot
	if err := c.Collect(context.Background(), &s); err != nil || s.GPU == nil {
		t.Fatal("primeira leitura deveria ter GPU")
	}
	f.readErr = errors.New("gpu sumiu")
	if err := c.Collect(context.Background(), &s); err != nil || s.GPU != nil {
		t.Fatalf("GPU deveria voltar a nil: %v %v", s.GPU, err)
	}
	if f.shutdowns != 1 {
		t.Fatalf("deveria liberar NVML ao falhar: %d", f.shutdowns)
	}
}

func TestNvidiaBackoffAndRecovery(t *testing.T) {
	f := &fakeNVML{initErr: errors.New("x")}
	clk := clock.NewFake(t0)
	c := NewNvidiaCollector(f, clk)
	var s Snapshot
	_ = c.Collect(context.Background(), &s) // tentativa 1
	_ = c.Collect(context.Background(), &s) // dentro do backoff: nao tenta
	if f.inits != 1 {
		t.Fatalf("inits=%d, quer 1", f.inits)
	}
	// backoff dobra: 1s, 2s, 4s ... teto 60s
	waits := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, 60 * time.Second, 60 * time.Second}
	for i, w := range waits {
		before := f.inits
		clk.Advance(w - time.Millisecond)
		_ = c.Collect(context.Background(), &s)
		if f.inits != before {
			t.Fatalf("passo %d: tentou antes do backoff %v", i, w)
		}
		clk.Advance(time.Millisecond)
		_ = c.Collect(context.Background(), &s)
		if f.inits != before+1 {
			t.Fatalf("passo %d: deveria tentar apos %v", i, w)
		}
	}
	f.initErr = nil
	clk.Advance(60 * time.Second)
	if err := c.Collect(context.Background(), &s); err != nil || s.GPU == nil {
		t.Fatal("deveria recuperar")
	}
}

func TestNvidiaReleaseShutsDown(t *testing.T) {
	f := &fakeNVML{}
	c := NewNvidiaCollector(f, clock.NewFake(t0))
	var s Snapshot
	_ = c.Collect(context.Background(), &s)
	c.(Releaser).Release()
	if f.shutdowns != 1 || f.live {
		t.Fatal("Release deveria chamar Shutdown")
	}
	c.(Releaser).Release() // idempotente
	if f.shutdowns != 1 {
		t.Fatal("Release duplo")
	}
	_ = c.Collect(context.Background(), &s)
	if f.inits != 2 || s.GPU == nil {
		t.Fatal("deveria reinicializar apos Release")
	}
}

func TestRealNVMLInitIsSafe(t *testing.T) {
	n := NewNVML()
	if err := n.Init(); err == nil {
		n.Shutdown() // máquina com NVIDIA: ok
	}
}

// blockingNVML trava em Utilization até ser liberado, ignorando qualquer ctx.
type blockingNVML struct {
	fakeNVML
	entered chan struct{}
	unblock chan struct{}
}

func (b *blockingNVML) Utilization() (uint32, error) {
	close(b.entered)
	<-b.unblock
	return 1, nil
}

func TestNvidiaReleaseNeverBlocksOnInFlightCollect(t *testing.T) {
	b := &blockingNVML{entered: make(chan struct{}), unblock: make(chan struct{})}
	c := NewNvidiaCollector(b, clock.NewFake(t0))
	done := make(chan struct{})
	go func() {
		var s Snapshot
		_ = c.Collect(context.Background(), &s)
		close(done)
	}()
	<-b.entered
	rel := make(chan struct{})
	go func() { c.(Releaser).Release(); close(rel) }()
	select {
	case <-rel:
	case <-time.After(2 * time.Second):
		t.Fatal("Release travou com coleta presa na NVML")
	}
	close(b.unblock)
	<-done
	if b.shutdowns != 1 {
		t.Fatalf("a coleta em voo deveria liberar ao terminar: %d", b.shutdowns)
	}
}

func TestNvidiaCanceledCtxSkipsNVML(t *testing.T) {
	f := &fakeNVML{}
	c := NewNvidiaCollector(f, clock.NewFake(t0))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var s Snapshot
	_ = c.Collect(ctx, &s)
	if f.inits != 0 || s.GPU != nil {
		t.Fatal("ctx cancelado nao deveria tocar a NVML")
	}
}
