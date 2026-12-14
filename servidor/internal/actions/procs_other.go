//go:build !windows

package actions

// aumidOf só existe no Windows.
func aumidOf(int) string { return "" }
