package app

import (
	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/metrics"
)

// SystemPlatform devolve as implementações reais do Linux.
func SystemPlatform() Platform {
	return Platform{
		GOOS:   "linux",
		Apps:   actions.NewSystemApps(),
		Term:   actions.NewSystemTerminator(),
		Win:    actions.NewSystemWindows(),
		Audio:  actions.NewSystemAudio(),
		Hotkey: actions.NewSystemHotkey(),
		Mic:    actions.NewSystemMic(),
		Media:  actions.NewSystemMedia(),
		NVML:   metrics.NewNVML(),
	}
}
