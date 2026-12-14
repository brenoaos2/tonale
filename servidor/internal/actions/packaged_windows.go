package actions

import (
	"errors"
	"image"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Acesso à pasta virtual AppsFolder e à ativação de apps empacotados por COM,
// sem shell.

var (
	ole32                       = windows.NewLazySystemDLL("ole32.dll")
	shell32                     = windows.NewLazySystemDLL("shell32.dll")
	kernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	procCoTaskMemFree           = ole32.NewProc("CoTaskMemFree")
	procCoCreateInstance        = ole32.NewProc("CoCreateInstance")
	procSHCreateItemFromParsing = shell32.NewProc("SHCreateItemFromParsingName")
	procGetObjectW              = gdi32.NewProc("GetObjectW")
	procGetApplicationUserModel = kernel32.NewProc("GetApplicationUserModelId")
)

var (
	iidShellItem         = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	bhidEnumItems        = windows.GUID{Data1: 0x94f60519, Data2: 0x2850, Data3: 0x4924, Data4: [8]byte{0xaa, 0x5a, 0xd1, 0x5e, 0x84, 0x86, 0x80, 0x39}}
	iidEnumShellItems    = windows.GUID{Data1: 0x70629033, Data2: 0xe363, Data3: 0x4a28, Data4: [8]byte{0xa5, 0x67, 0x0d, 0xb7, 0x80, 0x06, 0xe6, 0xd7}}
	iidImageFactory      = windows.GUID{Data1: 0xbcc18b79, Data2: 0xba16, Data3: 0x442f, Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b}}
	clsidActivationMgr   = windows.GUID{Data1: 0x45ba127d, Data2: 0x10a8, Data3: 0x46ea, Data4: [8]byte{0x8a, 0xb7, 0x56, 0xea, 0x90, 0x78, 0x94, 0x3c}}
	iidActivationManager = windows.GUID{Data1: 0x2e941141, Data2: 0x7f97, Data3: 0x4756, Data4: [8]byte{0xba, 0x1d, 0x9d, 0xec, 0xde, 0x89, 0x4a, 0x3d}}
)

// Posições nas vtables (depois de QueryInterface, AddRef e Release).
const (
	vtQueryInterface = 0
	vtRelease        = 2
	vtBindToHandler  = 3 // IShellItem
	vtDisplayName    = 5 // IShellItem
	vtNext           = 3 // IEnumShellItems
	vtGetImage       = 3 // IShellItemImageFactory
	vtActivateApp    = 3 // IApplicationActivationManager

	sigdnNormalDisplay  = 0
	sigdnParentRelative = 0x80018001
	siigbfIconOnly      = 0x4
	clsctxAll           = 0x17
)

var errCOM = errors.New("falha de COM")

// withCOM roda f numa thread própria com COM iniciado; a thread é descartada.
func withCOM(f func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
		if err == nil || errors.Is(err, syscall.Errno(1)) {
			defer windows.CoUninitialize()
		}
		f()
	}()
	<-done
}

// vcall chama o método da posição dada; verdadeiro em HRESULT S_OK.
func vcall(obj unsafe.Pointer, method int, args ...uintptr) bool {
	vtbl := *(**[16]uintptr)(obj)
	r, _, _ := syscall.SyscallN(vtbl[method], append([]uintptr{uintptr(obj)}, args...)...)
	return int32(r) == 0
}

func release(obj unsafe.Pointer) { vcall(obj, vtRelease) }

func shellItem(path string) (unsafe.Pointer, bool) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, false
	}
	var item unsafe.Pointer
	r, _, _ := procSHCreateItemFromParsing.Call(uintptr(unsafe.Pointer(p)), 0,
		uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item)))
	return item, int32(r) == 0 && item != nil
}

func displayName(item unsafe.Pointer, form uint32) string {
	var p *uint16
	if !vcall(item, vtDisplayName, uintptr(form), uintptr(unsafe.Pointer(&p))) || p == nil {
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return windows.UTF16PtrToString(p)
}

// scanPackagedApps lista os apps empacotados do menu Iniciar.
func scanPackagedApps() []AppEntry {
	var out []AppEntry
	withCOM(func() { out = enumAppsFolder() })
	return out
}

func enumAppsFolder() []AppEntry {
	folder, ok := shellItem("shell:AppsFolder")
	if !ok {
		return nil
	}
	defer release(folder)
	var items unsafe.Pointer
	if !vcall(folder, vtBindToHandler, 0, uintptr(unsafe.Pointer(&bhidEnumItems)),
		uintptr(unsafe.Pointer(&iidEnumShellItems)), uintptr(unsafe.Pointer(&items))) {
		return nil
	}
	defer release(items)
	var out []AppEntry
	for n := 0; n < maxAppsFolder; n++ {
		var item unsafe.Pointer
		var got uint32
		if !vcall(items, vtNext, 1, uintptr(unsafe.Pointer(&item)), uintptr(unsafe.Pointer(&got))) || got == 0 {
			break
		}
		out = appendPackaged(out, item)
		release(item)
	}
	return out
}

const maxAppsFolder = 2000

func appendPackaged(out []AppEntry, item unsafe.Pointer) []AppEntry {
	id := displayName(item, sigdnParentRelative)
	name := displayName(item, sigdnNormalDisplay)
	if !isPackagedID(id) || name == "" || isUninstaller(name) {
		return out
	}
	return append(out, packagedEntry(name, id))
}

// ActivatePackaged abre (ou traz à frente) um app empacotado.
func ActivatePackaged(aumid string) error {
	id, err := windows.UTF16PtrFromString(aumid)
	if err != nil {
		return ErrInvalid
	}
	result := errCOM
	withCOM(func() {
		var mgr unsafe.Pointer
		r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidActivationMgr)), 0, clsctxAll,
			uintptr(unsafe.Pointer(&iidActivationManager)), uintptr(unsafe.Pointer(&mgr)))
		if int32(r) != 0 || mgr == nil {
			return
		}
		defer release(mgr)
		var pid uint32
		if vcall(mgr, vtActivateApp, uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&pid))) {
			result = nil
		}
	})
	return result
}

// packagedIcon pede ao shell o ícone do app empacotado.
func packagedIcon(aumid string) []byte {
	var out []byte
	withCOM(func() { out = shellIcon(`shell:AppsFolder\` + aumid) })
	return out
}

func shellIcon(path string) []byte {
	item, ok := shellItem(path)
	if !ok {
		return nil
	}
	defer release(item)
	var factory unsafe.Pointer
	if !vcall(item, vtQueryInterface, uintptr(unsafe.Pointer(&iidImageFactory)), uintptr(unsafe.Pointer(&factory))) {
		return nil
	}
	defer release(factory)
	// SIZE é passado por valor: cx e cy num só registrador.
	size := uintptr(iconSize) | uintptr(iconSize)<<32
	var bitmap uintptr
	if !vcall(factory, vtGetImage, size, siigbfIconOnly, uintptr(unsafe.Pointer(&bitmap))) {
		return nil
	}
	defer procDeleteObject.Call(bitmap)
	return bitmapToPNG(bitmap)
}

type gdiBitmap struct {
	Type, Width, Height, WidthBytes int32
	Planes, BitsPixel               uint16
	Bits                            uintptr
}

func bitmapToPNG(bitmap uintptr) []byte {
	var bm gdiBitmap
	if r, _, _ := procGetObjectW.Call(bitmap, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		return nil
	}
	size := image.Pt(int(bm.Width), int(bm.Height))
	if size.X <= 0 || size.Y <= 0 || size.X > 4*iconSize || size.Y > 4*iconSize {
		return nil
	}
	pixels := dibits(bitmap, size.X, size.Y)
	unpremultiply(pixels)
	return bgraToPNG(pixels, nil, size.X, size.Y)
}

// unpremultiply desfaz o alfa pré-multiplicado dos bitmaps do shell.
func unpremultiply(bgra []byte) {
	for i := 0; i+3 < len(bgra); i += 4 {
		a := int(bgra[i+3])
		if a == 0 || a == 255 {
			continue
		}
		for c := i; c < i+3; c++ {
			bgra[c] = byte(min(255, int(bgra[c])*255/a))
		}
	}
}

// aumidOf devolve o AppUserModelID do processo, ou "" se não for empacotado.
func aumidOf(pid int) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var buf [256]uint16
	n := uint32(len(buf))
	r, _, _ := procGetApplicationUserModel.Call(uintptr(h), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}
