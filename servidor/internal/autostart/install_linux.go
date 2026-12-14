package autostart

import (
	"os"
)

// Install cria e habilita a unit systemd --user (sem root). Devolve o caminho da unit.
func Install(exe string) (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return installSystemd(cfg, exe, realRun)
}

// Uninstall desabilita e remove a unit.
func Uninstall() error {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	return uninstallSystemd(cfg, realRun)
}
