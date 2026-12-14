package actions

import (
	"slices"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procGetWindow            = user32.NewProc("GetWindow")
	procGetWindowLongPtrW    = user32.NewProc("GetWindowLongPtrW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	procShowWindow           = user32.NewProc("ShowWindow")
	procIsIconic             = user32.NewProc("IsIconic")
	procKeybdEvent           = user32.NewProc("keybd_event")
)

const (
	gwOwner        = 4
	gwlExStyle     = -20
	wsExToolWindow = 0x80
	swMinimize     = 6
	swRestore      = 9
	vkMenu         = 0x12
)

// Win32Windows usa o user32, sem shell.
type Win32Windows struct{}

// NewSystemWindows devolve o gerenciador de janelas do SO.
func NewSystemWindows() WindowManager { return Win32Windows{} }

// estado do EnumWindows de busca; o callback é único no processo.
var (
	findMu   sync.Mutex
	findPIDs map[uint32]bool
	findHit  uintptr
	findOnce sync.Once
	findCB   uintptr
)

// findProc para na primeira janela do app: EnumWindows segue a ordem Z, então
// é a usada por último.
func findProc(hwnd uintptr, _ uintptr) uintptr {
	if findPIDs[windowPID(hwnd)] && isAppWindow(hwnd) {
		findHit = hwnd
		return 0
	}
	return 1
}

func windowPID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// isAppWindow: visível, sem dona, com título e que não seja de ferramenta.
func isAppWindow(hwnd uintptr) bool {
	if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
		return false
	}
	if owner, _, _ := procGetWindow.Call(hwnd, gwOwner); owner != 0 {
		return false
	}
	index := int32(gwlExStyle)
	if style, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(index)); style&wsExToolWindow != 0 {
		return false
	}
	n, _, _ := procGetWindowTextLengthW.Call(hwnd)
	return n > 0
}

// IsFront implementa WindowManager.
func (Win32Windows) IsFront(pids []int) bool {
	fg := foreground()
	return fg != 0 && slices.Contains(pids, int(windowPID(fg)))
}

// Find implementa WindowManager. Se o app está na frente, devolve essa janela.
func (Win32Windows) Find(pids []int) (Window, bool, error) {
	set := make(map[uint32]bool, len(pids))
	for _, p := range pids {
		set[uint32(p)] = true
	}
	if fg := foreground(); fg != 0 && set[windowPID(fg)] {
		return Window{ID: uint64(fg), Front: true}, true, nil
	}
	findOnce.Do(func() { findCB = windows.NewCallback(findProc) })
	findMu.Lock()
	defer findMu.Unlock()
	findPIDs, findHit = set, 0
	procEnumWindows.Call(findCB, 0)
	return Window{ID: uint64(findHit)}, findHit != 0, nil
}

func foreground() uintptr {
	h, _, _ := procGetForegroundWindow.Call()
	return h
}

// Activate restaura e traz para a frente. O Windows nega o foco a processo em
// segundo plano; segurar ALT durante o pedido libera.
func (Win32Windows) Activate(w Window) error {
	hwnd := uintptr(w.ID)
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	if setForeground(hwnd) {
		return nil
	}
	procKeybdEvent.Call(vkMenu, 0, 0, 0)
	ok := setForeground(hwnd)
	procKeybdEvent.Call(vkMenu, 0, keyEventKeyUp, 0)
	if !ok {
		return ErrNoFocus
	}
	return nil
}

func setForeground(hwnd uintptr) bool {
	r, _, _ := procSetForegroundWindow.Call(hwnd)
	return r != 0
}

// Minimize implementa WindowManager.
func (Win32Windows) Minimize(w Window) error {
	procShowWindow.Call(uintptr(w.ID), swMinimize)
	return nil
}
