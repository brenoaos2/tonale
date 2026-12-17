package actions

import (
	"log/slog"
	"slices"
)

// Buttons conta os botões aprovados do aparelho.
func (s *Service) Buttons(deviceID string) int {
	n := 0
	for _, a := range s.ofDevice(deviceID) {
		if a.Approved && !a.Rejected {
			n++
		}
	}
	return n
}

// Adopt passa para deviceID as ações dos aparelhos que ele substituiu, para um
// novo pareamento do mesmo celular não perder os botões.
func (s *Service) Adopt(deviceID string, from []string) {
	for _, a := range s.reg.All() {
		if !slices.Contains(from, a.Device) {
			continue
		}
		if err := s.reg.Reassign(a.ID, deviceID); err != nil {
			slog.Warn("ação não transferida para o novo pareamento", "action", a.ID, "cause", err)
		}
	}
}
