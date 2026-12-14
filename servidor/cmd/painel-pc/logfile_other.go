//go:build !windows

package main

// logToFile: fora do Windows o log fica no stderr (journald no systemd).
func logToFile(string) func() { return func() {} }
