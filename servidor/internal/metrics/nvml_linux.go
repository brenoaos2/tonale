//go:build linux

package metrics

import (
	"fmt"

	"github.com/ebitengine/purego"
)

type puregoLib struct{ h uintptr }

func openNVML() (nvmlLib, error) {
	for _, name := range []string{"libnvidia-ml.so.1", "/usr/lib/wsl/lib/libnvidia-ml.so.1"} {
		if h, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			return &puregoLib{h: h}, nil
		}
	}
	return nil, fmt.Errorf("nvml: libnvidia-ml.so.1 não encontrada")
}

func (p *puregoLib) call(fn string, args ...uintptr) (uint32, error) {
	sym, err := purego.Dlsym(p.h, fn)
	if err != nil {
		return 0, err
	}
	r, _, _ := purego.SyscallN(sym, args...)
	return uint32(r), nil
}

func (p *puregoLib) close() { _ = purego.Dlclose(p.h) }
