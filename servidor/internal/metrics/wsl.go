package metrics

import (
	"context"
	"strconv"
	"strings"
	"time"

	"painelpc/servidor/internal/protocol"
)

// Estados do WSL.
const (
	wslRunning = "running"
	wslStopped = "stopped"
	wslHung    = "hung"
)

const (
	wslInterval = 7 * time.Second
	wslTop      = 3
)

type wslRunner func(ctx context.Context, args ...string) (string, error)

type wslCollector struct {
	bg  background[*protocol.WSL]
	run wslRunner
}

// NewWSL acompanha a saúde do WSL. Só o Windows o usa.
func NewWSL() Collector { return newWSL(wslExe) }

func newWSL(run wslRunner) *wslCollector {
	c := &wslCollector{run: run}
	c.bg = background[*protocol.WSL]{every: wslInterval, read: c.probe}
	return c
}

func (c *wslCollector) Name() string { return "wsl" }

// Collect implementa Collector.
func (c *wslCollector) Collect(_ context.Context, s *Snapshot) error {
	s.WSL = c.bg.get()
	return nil
}

// probe só entra numa distro que já esteja rodando: nunca acorda o WSL.
func (c *wslCollector) probe(ctx context.Context) *protocol.WSL {
	list, err := c.run(ctx, "--list", "--running", "--quiet")
	if ctx.Err() != nil {
		return &protocol.WSL{State: wslHung}
	}
	distro := pickDistro(list)
	if err != nil || distro == "" {
		return &protocol.WSL{State: wslStopped}
	}
	return c.inside(ctx, distro)
}

// pickDistro ignora as distros internas do Docker.
func pickDistro(list string) string {
	for _, line := range strings.Split(list, "\n") {
		name := strings.TrimSpace(line)
		if name != "" && !strings.HasPrefix(name, "docker-desktop") && !strings.ContainsAny(name, " :") {
			return name
		}
	}
	return ""
}

func (c *wslCollector) inside(ctx context.Context, distro string) *protocol.WSL {
	exec := func(argv ...string) (string, error) {
		return c.run(ctx, append([]string{"-d", distro, "--exec"}, argv...)...)
	}
	mem, err := exec("cat", "/proc/meminfo")
	w, ok := parseMeminfo(mem)
	if err != nil || !ok {
		return &protocol.WSL{State: wslHung}
	}
	w.State = wslRunning
	if up, err := exec("cat", "/proc/uptime"); err == nil {
		w.UptimeS = parseUptime(up)
	}
	if df, err := exec("df", "-B1", "--output=avail", "/"); err == nil {
		w.DiskFree = lastNumber(df)
	}
	if ps, err := exec("ps", "-eo", "rss=,comm="); err == nil {
		w.Top = parsePS(ps, wslTop)
	}
	return &w
}

func parseUptime(text string) uint64 {
	first, _, _ := strings.Cut(text, " ")
	v, _ := strconv.ParseFloat(first, 64)
	return uint64(v)
}

func lastNumber(text string) uint64 {
	f := strings.Fields(text)
	if len(f) == 0 {
		return 0
	}
	n, _ := strconv.ParseUint(f[len(f)-1], 10, 64)
	return n
}

type powerCollector struct{}

// NewPower informa tomada e bateria.
func NewPower() Collector { return powerCollector{} }

func (powerCollector) Name() string { return "power" }

// Collect implementa Collector.
func (powerCollector) Collect(_ context.Context, s *Snapshot) error {
	s.Power = readPower()
	return nil
}
