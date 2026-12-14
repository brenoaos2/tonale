//go:build windows

package metrics

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

type winLib struct{ dll *windows.DLL }

func openNVML() (nvmlLib, error) {
	candidates := []string{"nvml.dll"}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "NVIDIA Corporation", "NVSMI", "nvml.dll"))
	}
	var last error
	for _, c := range candidates {
		dll, err := windows.LoadDLL(c)
		if err == nil {
			return &winLib{dll: dll}, nil
		}
		last = err
	}
	return nil, last
}

func (w *winLib) call(fn string, args ...uintptr) (uint32, error) {
	proc, err := w.dll.FindProc(fn)
	if err != nil {
		return 0, err
	}
	r, _, _ := proc.Call(args...)
	return uint32(r), nil
}

func (w *winLib) close() { _ = w.dll.Release() }
