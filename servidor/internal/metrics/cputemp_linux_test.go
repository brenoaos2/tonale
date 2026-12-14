//go:build linux

package metrics

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCPUTempFromHwmon(t *testing.T) {
	root := t.TempDir()
	d := filepath.Join(root, "hwmon0")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "name"), []byte("coretemp\n"), 0o644)
	os.WriteFile(filepath.Join(d, "temp1_input"), []byte("45000\n"), 0o644)
	os.WriteFile(filepath.Join(d, "temp2_input"), []byte("61500\n"), 0o644)
	if v, ok := cpuTempFrom(root); !ok || v != 61.5 {
		t.Fatalf("got %v %v", v, ok)
	}
	if _, ok := cpuTempFrom(t.TempDir()); ok {
		t.Fatal("sem hwmon deveria ser false")
	}
}
