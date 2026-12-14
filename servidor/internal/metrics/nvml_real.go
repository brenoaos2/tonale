package metrics

import (
	"errors"
	"fmt"
	"unsafe"
)

// nvmlLib é a biblioteca dinâmica já aberta (sem cgo), por SO.
type nvmlLib interface {
	// call invoca uma função exportada e devolve o nvmlReturn_t (0 = sucesso).
	call(fn string, args ...uintptr) (uint32, error)
	close()
}

var errNVMLNotLoaded = errors.New("nvml: não inicializada")

type nvmlReal struct {
	lib    nvmlLib
	handle uintptr
	// Buffers de saída da chamada nativa ficam em campos (heap, endereço estável):
	// uma variável local poderia ir para a pilha, que o runtime pode copiar.
	util struct{ gpu, mem uint32 }
	mem  struct{ total, free, used uint64 }
	temp uint32
}

// NewNVML devolve a implementação real, que carrega nvml.dll / libnvidia-ml.so.1
// dinamicamente, sem cgo. Sem a biblioteca, Init falha.
func NewNVML() NVMLAPI { return &nvmlReal{} }

func (n *nvmlReal) Init() error {
	if n.lib != nil {
		return nil
	}
	lib, err := openNVML()
	if err != nil {
		return err
	}
	n.lib = lib
	if err := n.start(); err != nil {
		n.Shutdown()
		return err
	}
	return nil
}

func (n *nvmlReal) start() error {
	if err := n.check("nvmlInit_v2"); err != nil {
		return err
	}
	return n.check("nvmlDeviceGetHandleByIndex_v2", 0, uintptr(unsafe.Pointer(&n.handle)))
}

func (n *nvmlReal) check(fn string, args ...uintptr) error {
	if n.lib == nil {
		return errNVMLNotLoaded
	}
	rc, err := n.lib.call(fn, args...)
	if err != nil {
		return err
	}
	if rc != 0 {
		return fmt.Errorf("nvml: %s retornou %d", fn, rc)
	}
	return nil
}

func (n *nvmlReal) Utilization() (uint32, error) {
	err := n.check("nvmlDeviceGetUtilizationRates", n.handle, uintptr(unsafe.Pointer(&n.util)))
	return n.util.gpu, err
}

func (n *nvmlReal) Memory() (used, total uint64, err error) {
	err = n.check("nvmlDeviceGetMemoryInfo", n.handle, uintptr(unsafe.Pointer(&n.mem)))
	return n.mem.used, n.mem.total, err
}

func (n *nvmlReal) Temperature() (uint32, error) {
	err := n.check("nvmlDeviceGetTemperature", n.handle, 0, uintptr(unsafe.Pointer(&n.temp)))
	return n.temp, err
}

func (n *nvmlReal) Shutdown() {
	if n.lib == nil {
		return
	}
	_, _ = n.lib.call("nvmlShutdown")
	n.lib.close()
	n.lib, n.handle = nil, 0
}
