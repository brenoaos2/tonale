//go:build !windows

package metrics

import (
	"context"
	"errors"
	"time"

	"github.com/shirou/gopsutil/v4/process"

	"painelpc/servidor/internal/protocol"
)

func listProcTimes() ([]procTime, error) {
	ps, err := process.Processes()
	if err != nil {
		return nil, err
	}
	out := make([]procTime, 0, len(ps))
	for _, p := range ps {
		name, _ := p.Name()
		created, _ := p.CreateTime()
		t := procTime{PID: uint64(p.Pid), Created: created, Name: name}
		if c, err := p.Times(); err == nil {
			t.CPU = time.Duration((c.User + c.System) * float64(time.Second))
		}
		if m, err := p.MemoryInfo(); err == nil {
			t.Mem = m.RSS
		}
		out = append(out, t)
	}
	return out, nil
}

// wslExe só existe no Windows.
func wslExe(context.Context, ...string) (string, error) { return "", errors.ErrUnsupported }

func readPower() *protocol.Power { return nil }
