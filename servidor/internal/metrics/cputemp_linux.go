//go:build linux

package metrics

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var cpuSensorNames = map[string]bool{"coretemp": true, "k10temp": true, "zenpower": true, "cpu_thermal": true, "cpu-thermal": true}

// CPUTemp lê a temperatura da CPU em /sys/class/hwmon.
func CPUTemp() (float64, bool) { return cpuTempFrom("/sys/class/hwmon") }

func cpuTempFrom(root string) (float64, bool) {
	dirs, _ := filepath.Glob(filepath.Join(root, "hwmon*"))
	for _, d := range dirs {
		name, err := os.ReadFile(filepath.Join(d, "name"))
		if err != nil || !cpuSensorNames[strings.TrimSpace(string(name))] {
			continue
		}
		if v, ok := hottestInput(d); ok {
			return v, true
		}
	}
	return 0, false
}

func hottestInput(dir string) (float64, bool) {
	files, _ := filepath.Glob(filepath.Join(dir, "temp*_input"))
	best, found := 0.0, false
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		milli, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
		if err != nil || milli <= 0 {
			continue
		}
		if c := milli / 1000; !found || c > best {
			best, found = c, true
		}
	}
	return best, found
}
