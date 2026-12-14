//go:build windows

package metrics

import (
	"context"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/sensors"
)

// CPUTemp tenta a zona térmica ACPI sem privilégio. Sem acesso, devolve (0, false):
// nunca exige administrador nem driver.
func CPUTemp() (float64, bool) {
	tempCache.Lock()
	defer tempCache.Unlock()
	if !tempCache.at.IsZero() && time.Since(tempCache.at) < time.Second {
		return tempCache.v, tempCache.ok
	}
	tempCache.v, tempCache.ok = readCPUTemp()
	tempCache.at = time.Now()
	return tempCache.v, tempCache.ok
}

// tempCache evita uma consulta WMI por tick (até 5 Hz).
var tempCache struct {
	sync.Mutex
	at time.Time
	v  float64
	ok bool
}

func readCPUTemp() (v float64, ok bool) {
	defer func() {
		if recover() != nil {
			v, ok = 0, false
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stats, err := sensors.TemperaturesWithContext(ctx)
	if err != nil {
		return 0, false
	}
	for _, s := range stats {
		if s.Temperature > 0 && s.Temperature < 150 && (!ok || s.Temperature > v) {
			v, ok = s.Temperature, true
		}
	}
	return v, ok
}
