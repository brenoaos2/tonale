package app

import (
	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/metrics"
)

// SystemPlatform devolve as implementações reais do Windows.
func SystemPlatform() Platform {
	return Platform{
		GOOS: "windows",
		Apps: actions.NewSystemApps(),
		Term: actions.NewSystemTerminator(),
		Win:  actions.NewSystemWindows(),

		Packaged: actions.ActivatePackaged,
		Audio:    actions.NewSystemAudio(),
		Hotkey:   actions.NewSystemHotkey(),
		Mic:      actions.NewSystemMic(),
		Media:    actions.NewSystemMedia(),
		NVML:     metrics.NewNVML(),
	}
}
