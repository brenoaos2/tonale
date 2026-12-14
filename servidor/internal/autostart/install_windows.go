package autostart

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// Install grava HKCU\Software\Microsoft\Windows\CurrentVersion\Run (sem admin).
// Devolve o comando registrado.
func Install(exe string) (string, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, RunKeyPath, registry.SET_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	cmd := RenderRunKeyCommand(exe)
	return cmd, k.SetStringValue(RunValueName, cmd)
}

// Uninstall remove o valor do Run; não é erro se ele não existir.
func Uninstall() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, RunKeyPath, registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	if err := k.DeleteValue(RunValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
