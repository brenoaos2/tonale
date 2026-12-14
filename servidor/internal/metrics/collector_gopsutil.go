package metrics

import (
	"context"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
)

// gopsutilSource lê contadores reais; nunca bloqueia esperando intervalo.
type gopsutilSource struct{}

func (gopsutilSource) read(ctx context.Context) (reading, error) {
	var r reading
	ts, err := cpu.TimesWithContext(ctx, true)
	if err != nil {
		return r, err
	}
	r.cpu = ts
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return r, err
	}
	r.ramUsed, r.ramTotal = vm.Used, vm.Total
	// Disco e rede são opcionais: falha marca !ok e o coletor mantém o contador anterior.
	if io, err := disk.IOCountersWithContext(ctx); err == nil {
		r.diskR, r.diskW = sumDisk(io, isWholeDevice)
		r.diskOK = true
	}
	if nio, err := gnet.IOCountersWithContext(ctx, false); err == nil && len(nio) > 0 {
		r.netRx, r.netTx = nio[0].BytesRecv, nio[0].BytesSent
		r.netOK = true
	}
	return r, nil
}

// sumDisk soma só dispositivos inteiros, para não contar disco e partições em dobro.
func sumDisk(io map[string]disk.IOCountersStat, whole func(string) bool) (read, write uint64) {
	for name, d := range io {
		if whole(name) {
			read += d.ReadBytes
			write += d.WriteBytes
		}
	}
	return read, write
}
