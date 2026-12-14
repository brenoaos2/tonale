package actions

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

// NewSystemMic devolve o backend de microfone do SO.
func NewSystemMic() MicBackend { return WCAAudio{} }

// capture roda f numa thread com COM e o enumerador de dispositivos.
func capture(f func(en *wca.IMMDeviceEnumerator) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oe *ole.OleError
		if !errors.As(err, &oe) || oe.Code() != 1 {
			return err
		}
	}
	defer ole.CoUninitialize()
	var en *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &en); err != nil {
		return errors.Join(ErrUnavailable, err)
	}
	defer en.Release()
	return f(en)
}

func defaultMic(f func(dev *wca.IMMDevice) error) error {
	return capture(func(en *wca.IMMDeviceEnumerator) error {
		var dev *wca.IMMDevice
		if err := en.GetDefaultAudioEndpoint(wca.ECapture, wca.EConsole, &dev); err != nil {
			return errors.Join(ErrUnavailable, err)
		}
		defer dev.Release()
		return f(dev)
	})
}

// MicMuted informa se o microfone padrão está mudo.
func (WCAAudio) MicMuted() (bool, error) {
	var m bool
	err := defaultMic(func(dev *wca.IMMDevice) error {
		return endpoint(dev, func(aev *wca.IAudioEndpointVolume) error { return aev.GetMute(&m) })
	})
	return m, err
}

// SetMicMuted muda ou desmuda o microfone padrão.
func (WCAAudio) SetMicMuted(m bool) error {
	return defaultMic(func(dev *wca.IMMDevice) error {
		return endpoint(dev, func(aev *wca.IAudioEndpointVolume) error { return aev.SetMute(m, nil) })
	})
}

// Mics lista os microfones ativos.
func (WCAAudio) Mics() ([]Mic, error) {
	var def string
	_ = defaultMic(func(dev *wca.IMMDevice) error { return dev.GetId(&def) })
	var out []Mic
	err := capture(func(en *wca.IMMDeviceEnumerator) error {
		var all *wca.IMMDeviceCollection
		if err := en.EnumAudioEndpoints(wca.ECapture, wca.DEVICE_STATE_ACTIVE, &all); err != nil {
			return err
		}
		defer all.Release()
		var n uint32
		if err := all.GetCount(&n); err != nil {
			return err
		}
		for i := uint32(0); i < min(n, maxSessions); i++ {
			if m, ok := readMic(all, i); ok {
				m.Default = m.ID == def
				out = append(out, m)
			}
		}
		return nil
	})
	return out, err
}

func readMic(all *wca.IMMDeviceCollection, i uint32) (Mic, bool) {
	var dev *wca.IMMDevice
	if err := all.Item(i, &dev); err != nil {
		return Mic{}, false
	}
	defer dev.Release()
	var m Mic
	if err := dev.GetId(&m.ID); err != nil {
		return Mic{}, false
	}
	var store *wca.IPropertyStore
	if err := dev.OpenPropertyStore(wca.STGM_READ, &store); err != nil {
		return Mic{}, false
	}
	defer store.Release()
	var name wca.PROPVARIANT
	if err := store.GetValue(&wca.PKEY_Device_FriendlyName, &name); err != nil {
		return Mic{}, false
	}
	m.Name = name.String()
	return m, m.Name != ""
}

// A troca do dispositivo padrão não tem API pública: usa a interface
// IPolicyConfig, a mesma dos trocadores de áudio conhecidos.
var (
	clsidPolicyConfig = ole.NewGUID("{870af99c-171d-4f9e-af0d-e63df40c2bc9}")
	iidPolicyConfig   = ole.NewGUID("{f8679f50-850a-41cf-9c72-430f290290c8}")
)

const vtSetDefaultEndpoint = 13

// SetDefaultMic torna o microfone o padrão nos três papéis (console, mídia e
// comunicação).
func (WCAAudio) SetDefaultMic(id string) error {
	return capture(func(*wca.IMMDeviceEnumerator) error {
		unk, err := ole.CreateInstance(clsidPolicyConfig, iidPolicyConfig)
		if err != nil {
			return errors.Join(ErrUnavailable, err)
		}
		defer unk.Release()
		wid, err := syscall.UTF16PtrFromString(id)
		if err != nil {
			return ErrInvalid
		}
		vtbl := *(**[16]uintptr)(unsafe.Pointer(unk))
		for role := range uintptr(3) {
			r, _, _ := syscall.SyscallN(vtbl[vtSetDefaultEndpoint], uintptr(unsafe.Pointer(unk)), uintptr(unsafe.Pointer(wid)), role)
			if int32(r) < 0 {
				return ole.NewError(r)
			}
		}
		return nil
	})
}
