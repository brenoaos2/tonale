//go:build !linux

package metrics

func isWholeDevice(string) bool { return true }
