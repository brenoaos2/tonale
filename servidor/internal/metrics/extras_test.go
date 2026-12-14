package metrics

import (
	"context"
	"testing"
	"time"
)

func TestRankGroupsByNameAndNormalizesCPU(t *testing.T) {
	top := &topProcs{cores: 4}
	start := time.Now()
	procs := []procTime{
		{PID: 0, Name: "Idle", CPU: time.Hour},
		{PID: 1, Name: "chrome", Mem: 100},
		{PID: 2, Name: "chrome", Mem: 100},
		{PID: 3, Name: "vmmemWSL", Mem: 900},
	}
	first := top.rank(procs, start)
	if len(first) != 2 || first[0].Name != "vmmemWSL" || first[1].Count != 2 {
		t.Fatalf("sem delta, ordena por memória: %+v", first)
	}
	procs[1].CPU, procs[2].CPU = time.Second, time.Second
	got := top.rank(procs, start.Add(time.Second))
	if got[0].Name != "chrome" || got[0].CPU != 50 || got[0].Mem != 200 {
		t.Fatalf("got %+v", got)
	}
}

func TestBackgroundNeverBlocksTheTick(t *testing.T) {
	release := make(chan struct{})
	b := &background[int]{every: time.Hour, read: func(context.Context) int { <-release; return 7 }}
	if b.get() != 0 || b.get() != 0 {
		t.Fatal("deveria devolver o valor vazio sem esperar")
	}
	close(release)
	for range 100 {
		if b.get() == 7 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("resultado não chegou")
}

func TestParseMeminfoAndPS(t *testing.T) {
	w, ok := parseMeminfo("MemTotal: 16 kB\nMemAvailable: 4 kB\nSwapTotal: 8 kB\nSwapFree: 2 kB\n")
	if !ok || w.MemUsed != 12*1024 || w.SwapUsed != 6*1024 {
		t.Fatalf("got %+v %v", w, ok)
	}
	if _, ok := parseMeminfo("lixo"); ok {
		t.Fatal("lixo")
	}
	ps := parsePS(" 100 node\n  50 node\n 500 ng serve\n", 1)
	if len(ps) != 1 || ps[0].Name != "ng serve" || ps[0].Mem != 500*1024 {
		t.Fatalf("got %+v", ps)
	}
}
