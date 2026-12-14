package metrics

import (
	"context"
	"strings"
	"testing"
)

func TestWSLNeverEntersAStoppedDistro(t *testing.T) {
	var calls []string
	run := func(list string) wslRunner {
		return func(_ context.Context, args ...string) (string, error) {
			calls = append(calls, strings.Join(args, " "))
			if args[0] == "--list" {
				return list, nil
			}
			if args[len(args)-1] == "/proc/meminfo" {
				return "MemTotal: 10 kB\nMemAvailable: 5 kB\n", nil
			}
			return "", nil
		}
	}
	if got := newWSL(run("docker-desktop\n")).probe(context.Background()); got.State != wslStopped || len(calls) != 1 {
		t.Fatalf("got %+v %v", got, calls)
	}
	calls = nil
	got := newWSL(run("docker-desktop\r\nUbuntu\r\n")).probe(context.Background())
	if got.State != wslRunning || got.MemUsed != 5*1024 || !strings.HasPrefix(calls[1], "-d Ubuntu --exec") {
		t.Fatalf("got %+v %v", got, calls)
	}
}

func TestWSLTimeoutMeansHung(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	run := func(context.Context, ...string) (string, error) { return "", ctx.Err() }
	if got := newWSL(run).probe(ctx); got.State != wslHung {
		t.Fatalf("got %+v", got)
	}
}
