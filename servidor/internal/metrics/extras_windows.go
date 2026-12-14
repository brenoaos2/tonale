package metrics

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"painelpc/servidor/internal/protocol"
)

// listProcTimes usa uma única chamada ao sistema, sem abrir processos: assim
// também aparecem os protegidos, como o vmmemWSL.
func listProcTimes() ([]procTime, error) {
	size := uint32(1 << 20)
	var buf []byte
	var err error
	for range 5 {
		buf = make([]byte, size)
		var need uint32
		err = windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buf[0]), size, &need)
		if err == nil {
			break
		}
		size = max(need, size*2)
	}
	if err != nil {
		return nil, err
	}
	var out []procTime
	for off := uint32(0); ; {
		p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Pointer(&buf[off]))
		out = append(out, procTime{
			PID:     uint64(p.UniqueProcessID),
			Created: p.CreateTime,
			Name:    strings.TrimSuffix(p.ImageName.String(), ".exe"),
			CPU:     time.Duration(p.UserTime+p.KernelTime) * 100,
			Mem:     uint64(p.WorkingSetSize),
		})
		if p.NextEntryOffset == 0 {
			return out, nil
		}
		off += p.NextEntryOffset
	}
}

// wslExe roda o wsl.exe sem shell e sem piscar janela de console.
func wslExe(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "wsl.exe"), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "WSL_UTF8=1")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	return strings.ReplaceAll(string(out), "\x00", ""), err
}

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	powrprof                 = windows.NewLazySystemDLL("powrprof.dll")
	procGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
	procCallNtPowerInfo      = powrprof.NewProc("CallNtPowerInformation")
)

type systemPowerStatus struct {
	ACLine, BatteryFlag, BatteryPercent, Saver byte
	LifeTime, FullLifeTime                     uint32
}

type systemBatteryState struct {
	ACOnLine, Present, Charging, Discharging byte
	Spare                                    [4]byte
	MaxCapacity, RemainingCapacity           uint32
	Rate                                     int32 // mW; negativo descarregando
	EstimatedTime, Alert1, Alert2            uint32
}

const (
	noBattery          = 128
	unknownPercent     = 255
	systemBatteryInfo  = 5
	unknownBatteryRate = -0x80000000
)

// readPower informa tomada/bateria sem privilégio.
func readPower() *protocol.Power {
	var st systemPowerStatus
	if r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&st))); r == 0 {
		return nil
	}
	p := &protocol.Power{AC: st.ACLine == 1}
	if st.BatteryFlag&noBattery != 0 || st.BatteryPercent == unknownPercent {
		return p
	}
	pct := int(st.BatteryPercent)
	p.Battery = &pct
	var b systemBatteryState
	r, _, _ := procCallNtPowerInfo.Call(systemBatteryInfo, 0, 0, uintptr(unsafe.Pointer(&b)), unsafe.Sizeof(b))
	if r == 0 && b.Rate != 0 && b.Rate != unknownBatteryRate {
		w := float64(b.Rate/100) / 10
		p.Watts = &w
	}
	return p
}
