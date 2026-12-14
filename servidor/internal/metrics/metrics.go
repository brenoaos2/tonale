// Package metrics coleta métricas do sistema e as distribui sob demanda.
package metrics

import (
	"context"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/protocol"
)

// Snapshot é o instantâneo de métricas enviado aos clientes.
type Snapshot = protocol.Metrics

// Collector preenche parte de um Snapshot.
type Collector interface {
	Name() string
	Collect(ctx context.Context, s *Snapshot) error
}

// rate converte a diferença entre dois contadores acumulados em bytes/s.
// Contador que reinicia (cur < prev) ou intervalo não positivo dão 0.
func rate(prev, cur uint64, dt time.Duration) uint64 {
	if dt <= 0 || cur < prev {
		return 0
	}
	return uint64(float64(cur-prev) / dt.Seconds())
}

// reading é uma leitura crua dos contadores do sistema.
type reading struct {
	cpu               []cpu.TimesStat // por núcleo
	ramUsed, ramTotal uint64
	netRx, netTx      uint64
	diskR, diskW      uint64
	diskOK, netOK     bool // false = leitura falhou: manter o contador anterior
}

type source interface {
	read(ctx context.Context) (reading, error)
}

type systemCollector struct {
	src   source
	clk   clock.Clock
	temp  func() (float64, bool)
	mu    sync.Mutex
	prev  reading
	prevT time.Time
	has   bool
}

// NewSystemCollector coleta CPU, RAM, disco e rede via gopsutil. Taxas e uso de
// CPU vêm da diferença para o ciclo anterior; a primeira coleta dá 0.
func NewSystemCollector() Collector {
	return newSystemCollector(gopsutilSource{}, clock.Real{}, CPUTemp)
}

func newSystemCollector(src source, clk clock.Clock, temp func() (float64, bool)) *systemCollector {
	return &systemCollector{src: src, clk: clk, temp: temp}
}

func (c *systemCollector) Name() string { return "system" }

func (c *systemCollector) Collect(ctx context.Context, s *Snapshot) error {
	cur, err := c.src.read(ctx)
	if err != nil {
		return err
	}
	now := c.clk.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keepFailed(&cur)
	s.RAM.UsedB, s.RAM.TotalB = cur.ramUsed, cur.ramTotal
	if c.has {
		dt := now.Sub(c.prevT)
		s.Net.RxBps, s.Net.TxBps = rate(c.prev.netRx, cur.netRx, dt), rate(c.prev.netTx, cur.netTx, dt)
		s.Disk.ReadBps, s.Disk.WriteBps = rate(c.prev.diskR, cur.diskR, dt), rate(c.prev.diskW, cur.diskW, dt)
		s.CPU.Usage, s.CPU.PerCore = cpuUsage(c.prev.cpu, cur.cpu)
	} else {
		s.Net, s.Disk = protocol.Net{}, protocol.Disk{}
		s.CPU.Usage, s.CPU.PerCore = 0, make([]float64, len(cur.cpu))
	}
	c.prev, c.prevT, c.has = cur, now, true
	s.CPU.TempC = nil
	if v, ok := c.temp(); ok {
		s.CPU.TempC = &v
	}
	return nil
}

// keepFailed troca contadores que falharam pelos anteriores, para a taxa seguinte
// não virar um pico (contador 0 -> valor real).
func (c *systemCollector) keepFailed(cur *reading) {
	if !c.has {
		return
	}
	if !cur.diskOK {
		cur.diskR, cur.diskW = c.prev.diskR, c.prev.diskW
	}
	if !cur.netOK {
		cur.netRx, cur.netTx = c.prev.netRx, c.prev.netTx
	}
}

// Release descarta a linha de base: após ociosidade, a próxima coleta recomeça.
func (c *systemCollector) Release() {
	c.mu.Lock()
	c.has = false
	c.mu.Unlock()
}

func busyTotal(t cpu.TimesStat) (busy, total float64) {
	total = t.User + t.System + t.Nice + t.Idle + t.Iowait + t.Irq + t.Softirq + t.Steal
	return total - t.Idle - t.Iowait, total
}

func percent(prev, cur cpu.TimesStat) float64 {
	pb, pt := busyTotal(prev)
	cb, ct := busyTotal(cur)
	if ct <= pt {
		return 0
	}
	v := (cb - pb) / (ct - pt) * 100
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// cpuUsage devolve o uso total (média dos núcleos) e por núcleo entre duas leituras.
func cpuUsage(prev, cur []cpu.TimesStat) (float64, []float64) {
	per := make([]float64, len(cur))
	if len(prev) != len(cur) || len(cur) == 0 {
		return 0, per
	}
	var sum float64
	for i := range cur {
		per[i] = percent(prev[i], cur[i])
		sum += per[i]
	}
	return sum / float64(len(cur)), per
}
