package actions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const appCatalogTTL = 5 * time.Minute

// NewSystemApps cria o catálogo de apps instalados lendo os .desktop do XDG.
func NewSystemApps() *AppCatalog {
	apps := NewAppCatalog(func() []AppEntry { return scanDesktopDirs(xdgAppDirs()) }, appCatalogTTL)
	apps.SetIconLoader(loadAppIcon)
	return apps
}

func xdgAppDirs() []string {
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		home = filepath.Join(os.Getenv("HOME"), ".local", "share")
	}
	dirs := []string{filepath.Join(home, "applications")}
	data := os.Getenv("XDG_DATA_DIRS")
	if data == "" {
		data = "/usr/local/share:/usr/share"
	}
	for _, d := range strings.Split(data, ":") {
		if d != "" {
			dirs = append(dirs, filepath.Join(d, "applications"))
		}
	}
	return dirs
}

// SignalTerminator envia SIGTERM (gracioso) ou SIGKILL (forçado).
type SignalTerminator struct{}

// Terminate implementa Terminator.
func (SignalTerminator) Terminate(pid int, force bool) error {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	err := syscall.Kill(pid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return ErrGone
	}
	return err
}

// NewSystemTerminator devolve o Terminator do SO.
func NewSystemTerminator() Terminator { return SignalTerminator{} }
