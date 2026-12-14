// Package app monta o servidor completo (coletores, pareamento, ações,
// transporte, administração e download do APK) e cuida do ciclo de vida.
package app

import (
	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/metrics"
)

// Platform reúne as peças que dependem do SO. Os testes injetam fakes.
type Platform struct {
	GOOS   string
	Apps   *actions.AppCatalog
	Term   actions.Terminator
	Win    actions.WindowManager // nil = sem controle de janelas
	Audio  actions.AudioBackend
	Hotkey actions.HotkeyBackend
	Media  actions.MediaBackend
	NVML   metrics.NVMLAPI
	Mic    actions.MicBackend // nil = sem microfone
	// Packaged abre apps empacotados (só Windows).
	Packaged func(aumid string) error
}
