package main

import (
	"log"
	"os"
	"path/filepath"
)

// logToFile: o binário windowsgui não tem console, então o log vai para dir/painel-pc.log.
func logToFile(dir string) func() {
	_ = os.MkdirAll(dir, 0o700)
	f, err := os.OpenFile(filepath.Join(dir, "painel-pc.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return func() {}
	}
	log.SetOutput(f)
	return func() { _ = f.Close() }
}
