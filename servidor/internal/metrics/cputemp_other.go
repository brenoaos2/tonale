//go:build !linux && !windows

package metrics

// CPUTemp não é suportada neste sistema.
func CPUTemp() (float64, bool) { return 0, false }
