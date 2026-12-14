package actions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const appCatalogTTL = 5 * time.Minute

// NewSystemApps cria o catálogo de apps instalados lendo os atalhos do menu Iniciar.
func NewSystemApps() *AppCatalog {
	apps := NewAppCatalog(func() []AppEntry {
		return mergeApps(scanStartMenu(startMenuDirs()), scanPackagedApps())
	}, appCatalogTTL)
	apps.SetIconLoader(loadAppIcon)
	return apps
}

func startMenuDirs() []string {
	var dirs []string
	if pd := os.Getenv("ProgramData"); pd != "" {
		dirs = append(dirs, filepath.Join(pd, `Microsoft\Windows\Start Menu\Programs`))
	}
	if ad := os.Getenv("AppData"); ad != "" {
		dirs = append(dirs, filepath.Join(ad, `Microsoft\Windows\Start Menu\Programs`))
	}
	return dirs
}

func scanStartMenu(roots []string) []AppEntry {
	seen := map[string]bool{}
	var out []AppEntry
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".lnk") {
				if e, ok := lnkToApp(p); ok && !seen[e.ID] {
					seen[e.ID] = true
					out = append(out, e)
				}
			}
			return nil
		})
	}
	return out
}

func lnkToApp(path string) (AppEntry, bool) {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if isUninstaller(name) {
		return AppEntry{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return AppEntry{}, false
	}
	argv, err := lnkToArgv(data)
	if err != nil {
		return AppEntry{}, false
	}
	return newAppEntry(appID(path), name, argv, nil), true
}

func isUninstaller(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "uninstall") || strings.Contains(n, "desinstal")
}

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procPostMessageW             = user32.NewProc("PostMessageW")
)

const wmClose = 0x0010

// WindowsTerminator manda WM_CLOSE às janelas de topo do PID (gracioso) ou TerminateProcess (forçado).
type WindowsTerminator struct{}

// NewSystemTerminator devolve o Terminator do SO.
func NewSystemTerminator() Terminator { return WindowsTerminator{} }

// Terminate implementa Terminator.
func (WindowsTerminator) Terminate(pid int, force bool) error {
	if force {
		return killProcess(uint32(pid))
	}
	return closeWindowsOf(uint32(pid))
}

func killProcess(pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return openProcessErr(err)
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

// openProcessErr: só "não existe" vira ErrGone; acesso negado é erro de permissão.
func openProcessErr(err error) error {
	switch {
	case errors.Is(err, windows.ERROR_INVALID_PARAMETER):
		return ErrGone
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return fmt.Errorf("%w: %v", os.ErrPermission, err)
	}
	return err
}

// enumState é o estado do EnumWindows, protegido por enumMu (o callback é único no processo).
var (
	enumMu            sync.Mutex
	enumPID           uint32
	enumPosted        bool
	enumOnce          sync.Once
	enumCB            uintptr
	onCallbackCreated func() // gancho só de teste
)

func enumProc(hwnd uintptr, _ uintptr) uintptr {
	var wpid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
	if wpid != enumPID {
		return 1
	}
	if r, _, _ := procPostMessageW.Call(hwnd, wmClose, 0, 0); r != 0 {
		enumPosted = true
	}
	return 1
}

func enumCallback() uintptr {
	enumOnce.Do(func() {
		if onCallbackCreated != nil {
			onCallbackCreated()
		}
		enumCB = windows.NewCallback(enumProc)
	})
	return enumCB
}

// closeWindowsOf posta WM_CLOSE em cada janela de topo do processo. Sem janela: ErrUnavailable.
func closeWindowsOf(pid uint32) error {
	cb := enumCallback()
	enumMu.Lock()
	defer enumMu.Unlock()
	enumPID, enumPosted = pid, false
	procEnumWindows.Call(cb, 0)
	if !enumPosted {
		return ErrUnavailable
	}
	return nil
}
