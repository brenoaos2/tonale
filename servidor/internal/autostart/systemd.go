package autostart

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// runFunc executa um comando com argv fixo (sem shell); injetável nos testes.
type runFunc func(name string, args ...string) error

func userCtl(run runFunc, args ...string) error {
	return run("systemctl", append([]string{"--user"}, args...)...)
}

// importSessionEnv roda DENTRO da sessão gráfica (onde as variáveis existem) e as
// passa ao manager do systemd --user e ao ambiente de ativação do D-Bus.
func importSessionEnv(run runFunc) error {
	err1 := userCtl(run, append([]string{"import-environment"}, SessionEnvVars...)...)
	err2 := run("dbus-update-activation-environment", append([]string{"--systemd"}, SessionEnvVars...)...)
	return errors.Join(err1, err2)
}

func installSystemd(configDir, exe string, run runFunc) (string, error) {
	dir := filepath.Join(configDir, "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, UnitName)
	if err := os.WriteFile(path, []byte(RenderSystemdUnit(exe)), 0o644); err != nil {
		return "", err
	}
	if err := importSessionEnv(run); err != nil {
		return path, fmt.Errorf("unit criada, mas o ambiente da sessão não foi importado: %w", err)
	}
	if err := userCtl(run, "daemon-reload"); err != nil {
		return path, err
	}
	return path, userCtl(run, "enable", UnitName)
}

func uninstallSystemd(configDir string, run runFunc) error {
	path := filepath.Join(configDir, "systemd", "user", UnitName)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	_ = userCtl(run, "disable", UnitName) // pode já estar desabilitada
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return userCtl(run, "daemon-reload")
}

// realRun executa o comando de verdade.
func realRun(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return errors.New(name + ": " + err.Error() + ": " + string(out))
	}
	return nil
}
