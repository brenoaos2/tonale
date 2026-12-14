package metrics

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"painelpc/servidor/internal/protocol"
)

// background guarda o último resultado de uma leitura lenta, refeita fora do
// tick: uma sonda travada nunca segura CPU e RAM.
type background[T any] struct {
	every time.Duration
	read  func(context.Context) T

	mu      sync.Mutex
	value   T
	at      time.Time
	running bool
}

const backgroundTimeout = 8 * time.Second

func (b *background[T]) get() T {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.running && time.Since(b.at) >= b.every {
		b.running = true
		go b.refresh()
	}
	return b.value
}

func (b *background[T]) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), backgroundTimeout)
	defer cancel()
	v := b.read(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.value, b.at, b.running = v, time.Now(), false
}

// procTime é um processo cru: tempo de CPU acumulado e memória.
type procTime struct {
	PID     uint64
	Created int64
	Name    string
	CPU     time.Duration
	Mem     uint64
}

// topProcs é o coletor dos processos mais pesados.
type topProcs struct {
	bg    background[[]protocol.ProcUse]
	list  func() ([]procTime, error)
	cores int

	prev  map[procKeyID]time.Duration
	prevT time.Time
}

type procKeyID struct {
	pid     uint64
	created int64
}

const (
	topN        = 5
	topInterval = 2 * time.Second
)

// NewTopProcs coleta os processos que mais pesam, somados por nome.
func NewTopProcs(cores int) Collector {
	t := &topProcs{list: listProcTimes, cores: max(1, cores)}
	t.bg = background[[]protocol.ProcUse]{every: topInterval, read: t.sample}
	return t
}

func (t *topProcs) Name() string { return "top" }

// Collect implementa Collector: só copia o último resultado.
func (t *topProcs) Collect(_ context.Context, s *Snapshot) error {
	s.Top = t.bg.get()
	return nil
}

// sample roda uma por vez (garantido por background).
func (t *topProcs) sample(context.Context) []protocol.ProcUse {
	procs, err := t.list()
	if err != nil {
		return nil
	}
	return t.rank(procs, time.Now())
}

// rank soma por nome; CPU é a fração de todos os núcleos desde a amostra anterior.
func (t *topProcs) rank(procs []procTime, now time.Time) []protocol.ProcUse {
	dt := now.Sub(t.prevT)
	cur := make(map[procKeyID]time.Duration, len(procs))
	byName := map[string]*protocol.ProcUse{}
	for _, p := range procs {
		if p.PID == 0 { // processo ocioso
			continue
		}
		key := procKeyID{p.PID, p.Created}
		cur[key] = p.CPU
		u := byName[p.Name]
		if u == nil {
			u = &protocol.ProcUse{Name: p.Name}
			byName[p.Name] = u
		}
		u.Count++
		u.Mem += p.Mem
		if old, ok := t.prev[key]; ok && dt > 0 && p.CPU >= old {
			u.CPU += float64(p.CPU-old) / float64(dt) / float64(t.cores) * 100
		}
	}
	t.prev, t.prevT = cur, now
	return heaviest(byName, topN)
}

// heaviest ordena por CPU e, empatando (ou sem leitura ainda), por memória.
func heaviest(byName map[string]*protocol.ProcUse, n int) []protocol.ProcUse {
	all := make([]protocol.ProcUse, 0, len(byName))
	for _, u := range byName {
		u.CPU = float64(int(min(u.CPU, 100)*10+0.5)) / 10
		all = append(all, *u)
	}
	slices.SortFunc(all, func(a, b protocol.ProcUse) int {
		switch {
		case a.CPU != b.CPU:
			return compare(b.CPU, a.CPU)
		case a.Mem != b.Mem:
			return compare(float64(b.Mem), float64(a.Mem))
		}
		return strings.Compare(a.Name, b.Name)
	})
	return all[:min(n, len(all))]
}

func compare(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// parseMeminfo lê usado e total (bytes) de RAM e swap de /proc/meminfo.
func parseMeminfo(text string) (w protocol.WSL, ok bool) {
	kb := map[string]uint64{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			n, _ := strconv.ParseUint(f[1], 10, 64)
			kb[strings.TrimSuffix(f[0], ":")] = n * 1024
		}
	}
	if kb["MemTotal"] == 0 || kb["MemAvailable"] > kb["MemTotal"] {
		return w, false
	}
	w.MemTotal, w.MemUsed = kb["MemTotal"], kb["MemTotal"]-kb["MemAvailable"]
	w.SwapTotal = kb["SwapTotal"]
	w.SwapUsed = w.SwapTotal - min(kb["SwapFree"], w.SwapTotal)
	return w, true
}

// parsePS lê as linhas `rss comm` do ps e soma por nome.
func parsePS(text string, n int) []protocol.ProcUse {
	byName := map[string]*protocol.ProcUse{}
	for _, line := range strings.Split(text, "\n") {
		rss, name, ok := strings.Cut(strings.TrimSpace(line), " ")
		kb, err := strconv.ParseUint(rss, 10, 64)
		if !ok || err != nil {
			continue
		}
		name = strings.TrimSpace(name)
		u := byName[name]
		if u == nil {
			u = &protocol.ProcUse{Name: name}
			byName[name] = u
		}
		u.Count++
		u.Mem += kb * 1024
	}
	return heaviest(byName, n)
}
