//go:build linux

package metrics

import (
	"os"
	"strings"
)

// isWholeDevice: dispositivos inteiros aparecem em /sys/block (partições ficam
// dentro deles); loop e ram são ignorados.
func isWholeDevice(name string) bool {
	if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") {
		return false
	}
	_, err := os.Stat("/sys/block/" + name)
	return err == nil
}
