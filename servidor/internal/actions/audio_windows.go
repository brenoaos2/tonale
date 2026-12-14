package actions

import (
	"errors"
	"math"
	"runtime"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
	"golang.org/x/sys/windows"
)

// WCAAudio usa WASAPI (go-wca). Cada chamada roda numa thread do SO com COM próprio,
// então o backend não guarda ponteiros COM entre chamadas.
type WCAAudio struct{}

// NewSystemAudio devolve o backend de áudio do SO.
func NewSystemAudio() AudioBackend { return WCAAudio{} }

// com roda f numa thread travada com COM inicializado e o dispositivo de saída padrão ativo.
func com(f func(dev *wca.IMMDevice) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oe *ole.OleError
		// S_FALSE (já inicializado nesta thread) não é erro.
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
	var dev *wca.IMMDevice
	if err := en.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &dev); err != nil {
		return errors.Join(ErrUnavailable, err)
	}
	defer dev.Release()
	return f(dev)
}

func endpoint(dev *wca.IMMDevice, f func(aev *wca.IAudioEndpointVolume) error) error {
	var aev *wca.IAudioEndpointVolume
	if err := dev.Activate(wca.IID_IAudioEndpointVolume, wca.CLSCTX_ALL, nil, &aev); err != nil {
		return err
	}
	defer aev.Release()
	return f(aev)
}

// Available: há dispositivo de saída padrão.
func (WCAAudio) Available() bool { return com(func(*wca.IMMDevice) error { return nil }) == nil }

// Volume devolve o volume mestre (0 a 100).
func (WCAAudio) Volume() (float64, error) {
	var v float32
	err := com(func(dev *wca.IMMDevice) error {
		return endpoint(dev, func(aev *wca.IAudioEndpointVolume) error { return aev.GetMasterVolumeLevelScalar(&v) })
	})
	return math.Round(float64(v) * 100), err
}

// SetVolume ajusta o volume mestre (0 a 100).
func (WCAAudio) SetVolume(v float64) error {
	return com(func(dev *wca.IMMDevice) error {
		return endpoint(dev, func(aev *wca.IAudioEndpointVolume) error {
			return aev.SetMasterVolumeLevelScalar(float32(v/100), nil)
		})
	})
}

// Muted informa se o dispositivo está mudo.
func (WCAAudio) Muted() (bool, error) {
	var m bool
	err := com(func(dev *wca.IMMDevice) error {
		return endpoint(dev, func(aev *wca.IAudioEndpointVolume) error { return aev.GetMute(&m) })
	})
	return m, err
}

// SetMuted muda ou desmuda o dispositivo.
func (WCAAudio) SetMuted(m bool) error {
	return com(func(dev *wca.IMMDevice) error {
		return endpoint(dev, func(aev *wca.IAudioEndpointVolume) error { return aev.SetMute(m, nil) })
	})
}

// Sessions lista as sessões de áudio dos apps (processo e volume).
func (WCAAudio) Sessions() ([]AudioSession, error) {
	var out []AudioSession
	err := com(func(dev *wca.IMMDevice) error {
		return eachSession(dev, func(s sessionRef) {
			if v, err := s.volume(); err == nil {
				out = append(out, AudioSession{Proc: s.proc, Volume: v})
			}
		})
	})
	return out, err
}

// SetSessionVolume ajusta o volume de todas as sessões do processo.
func (WCAAudio) SetSessionVolume(proc string, v float64) error {
	found := false
	var setErr error
	err := com(func(dev *wca.IMMDevice) error {
		return eachSession(dev, func(s sessionRef) {
			if s.proc != proc {
				return
			}
			found = true
			if err := s.setVolume(v); err != nil {
				setErr = err
			}
		})
	})
	if err != nil || setErr != nil {
		return errors.Join(err, setErr)
	}
	if !found {
		return ErrUnavailable
	}
	return nil
}

// sessionRef é uma sessão aberta durante eachSession (só vale dentro do callback).
type sessionRef struct {
	proc string
	sav  *wca.ISimpleAudioVolume
}

func (s sessionRef) volume() (float64, error) {
	var f float32
	err := s.sav.GetMasterVolume(&f)
	return math.Round(float64(f) * 100), err
}

func (s sessionRef) setVolume(v float64) error { return s.sav.SetMasterVolume(float32(v/100), nil) }

// eachSession chama f para cada sessão com processo identificável.
func eachSession(dev *wca.IMMDevice, f func(sessionRef)) error {
	var mgr *wca.IAudioSessionManager2
	if err := dev.Activate(wca.IID_IAudioSessionManager2, wca.CLSCTX_ALL, nil, &mgr); err != nil {
		return err
	}
	defer mgr.Release()
	var en *wca.IAudioSessionEnumerator
	if err := mgr.GetSessionEnumerator(&en); err != nil {
		return err
	}
	defer en.Release()
	var n int
	if err := en.GetCount(&n); err != nil {
		return err
	}
	for i := 0; i < min(n, maxSessions); i++ {
		visitSession(en, i, f)
	}
	return nil
}

func visitSession(en *wca.IAudioSessionEnumerator, i int, f func(sessionRef)) {
	var ctl *wca.IAudioSessionControl
	if err := en.GetSession(i, &ctl); err != nil {
		return
	}
	defer ctl.Release()
	proc, ok := sessionProc(ctl)
	if !ok {
		return
	}
	disp, err := ctl.QueryInterface(wca.IID_ISimpleAudioVolume)
	if err != nil {
		return
	}
	sav := (*wca.ISimpleAudioVolume)(unsafe.Pointer(disp))
	defer sav.Release()
	f(sessionRef{proc: proc, sav: sav})
}

// sessionProc devolve o nome normalizado do executável da sessão (ignora a sessão do sistema).
func sessionProc(ctl *wca.IAudioSessionControl) (string, bool) {
	disp, err := ctl.QueryInterface(wca.IID_IAudioSessionControl2)
	if err != nil {
		return "", false
	}
	ctl2 := (*wca.IAudioSessionControl2)(unsafe.Pointer(disp))
	defer ctl2.Release()
	var pid uint32
	if err := ctl2.GetProcessId(&pid); err != nil || pid == 0 {
		return "", false
	}
	return processKey(pid)
}

func processKey(pid uint32) (string, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", false
	}
	return procKey(windows.UTF16ToString(buf[:size])), true
}
