package metrics

import (
	"context"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"

	"painelpc/servidor/internal/clock"
)

func TestRate(t *testing.T) {
	cases := []struct {
		name      string
		prev, cur uint64
		dt        time.Duration
		want      uint64
	}{
		{"um segundo", 1000, 3000, time.Second, 2000},
		{"meio segundo", 0, 500, 500 * time.Millisecond, 1000},
		{"contador reinicia", 5000, 100, time.Second, 0},
		{"dt zero", 1, 100, 0, 0},
		{"dt negativo", 1, 100, -time.Second, 0},
		{"sem variacao", 7, 7, time.Second, 0},
	}
	for _, c := range cases {
		if got := rate(c.prev, c.cur, c.dt); got != c.want {
			t.Errorf("%s: rate=%d, quer %d", c.name, got, c.want)
		}
	}
}

type fakeSource struct {
	reads []reading
	i     int
	err   error
}

func (f *fakeSource) read(context.Context) (reading, error) {
	if f.err != nil {
		return reading{}, f.err
	}
	r := f.reads[f.i]
	if f.i < len(f.reads)-1 {
		f.i++
	}
	return r, nil
}

func times(user, idle float64) []cpu.TimesStat {
	return []cpu.TimesStat{{User: user, Idle: idle}, {User: user, Idle: idle}}
}

func TestSnapshotRatesFromDeltas(t *testing.T) {
	clk := clock.NewFake(time.Unix(1000, 0))
	src := &fakeSource{reads: []reading{
		{cpu: times(0, 0), ramUsed: 10, ramTotal: 100, netRx: 1000, netTx: 0, diskR: 0, diskW: 0, diskOK: true, netOK: true},
		{cpu: times(25, 75), ramUsed: 20, ramTotal: 100, netRx: 4000, netTx: 500, diskR: 2000, diskW: 100, diskOK: true, netOK: true},
	}}
	c := newSystemCollector(src, clk, func() (float64, bool) { return 0, false })
	var s Snapshot
	if err := c.Collect(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	if s.Net.RxBps != 0 {
		t.Fatalf("primeira leitura nao tem taxa: %d", s.Net.RxBps)
	}
	clk.Advance(time.Second)
	if err := c.Collect(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	if s.Net.RxBps != 3000 || s.Net.TxBps != 500 || s.Disk.ReadBps != 2000 || s.Disk.WriteBps != 100 {
		t.Fatalf("taxas erradas: %+v %+v", s.Net, s.Disk)
	}
	if s.CPU.Usage != 25 || len(s.CPU.PerCore) != 2 || s.CPU.PerCore[0] != 25 || s.CPU.PerCore[1] != 25 {
		t.Fatalf("cpu errada: %+v", s.CPU)
	}
	if s.RAM.UsedB != 20 || s.RAM.TotalB != 100 {
		t.Fatalf("ram: %+v", s.RAM)
	}
}

func TestTempUnavailableLeavesNil(t *testing.T) {
	clk := clock.NewFake(time.Unix(1000, 0))
	src := &fakeSource{reads: []reading{{cpu: times(0, 0)}}}
	c := newSystemCollector(src, clk, func() (float64, bool) { return 0, false })
	var s Snapshot
	if err := c.Collect(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	if s.CPU.TempC != nil {
		t.Fatal("TempC deveria ser nil")
	}
	c = newSystemCollector(src, clk, func() (float64, bool) { return 55.5, true })
	if err := c.Collect(context.Background(), &s); err != nil || s.CPU.TempC == nil || *s.CPU.TempC != 55.5 {
		t.Fatalf("TempC esperado 55.5: %v %v", s.CPU.TempC, err)
	}
}

func TestRealCollectorRuns(t *testing.T) {
	c := NewSystemCollector()
	var s Snapshot
	if err := c.Collect(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	if s.RAM.TotalB == 0 {
		t.Fatal("RAM total zero")
	}
}

func TestTransientDiskNetFailureKeepsPrevCounters(t *testing.T) {
	clk := clock.NewFake(time.Unix(1000, 0))
	src := &fakeSource{reads: []reading{
		{cpu: times(0, 0), netRx: 1_000_000, diskR: 5_000_000, diskOK: true, netOK: true},
		{cpu: times(1, 1)}, // disco e rede falharam: contadores 0, flags false
		{cpu: times(2, 2), netRx: 1_001_000, diskR: 5_002_000, diskOK: true, netOK: true},
	}}
	c := newSystemCollector(src, clk, func() (float64, bool) { return 0, false })
	var s Snapshot
	for i, want := range []uint64{0, 0, 1000} {
		if err := c.Collect(context.Background(), &s); err != nil {
			t.Fatal(err)
		}
		if s.Net.RxBps != want {
			t.Fatalf("leitura %d: rx=%d, quer %d (pico falso?)", i, s.Net.RxBps, want)
		}
		clk.Advance(time.Second)
	}
	if s.Disk.ReadBps != 2000 {
		t.Fatalf("disk=%d", s.Disk.ReadBps)
	}
}

func TestSumDiskIgnoresPartitions(t *testing.T) {
	io := map[string]disk.IOCountersStat{
		"sda":   {ReadBytes: 100, WriteBytes: 10},
		"sda1":  {ReadBytes: 60, WriteBytes: 6},
		"loop0": {ReadBytes: 999, WriteBytes: 999},
	}
	whole := func(n string) bool { return n == "sda" }
	if r, w := sumDisk(io, whole); r != 100 || w != 10 {
		t.Fatalf("r=%d w=%d", r, w)
	}
}

func TestIsWholeDeviceRejectsLoopAndRam(t *testing.T) {
	if isWholeDevice("loop0") && isWholeDevice("ram0") {
		t.Fatal("loop/ram nao sao discos")
	}
}
