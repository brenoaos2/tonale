package actions

import (
	"cmp"
	"slices"
	"strings"
)

// DeckEntry é um botão do deck aberto no navegador do próprio PC.
type DeckEntry struct {
	ID     string `json:"id"`
	Device string `json:"-"`
	Label  string `json:"label"`
	Kind   string `json:"kind"`
}

// Label devolve o nome legível de uma ação.
func (s *Service) Label(a Action) string {
	switch a.Kind {
	case KindURL:
		return a.Params["url"]
	case KindHotkey:
		return a.Params["combo"]
	case KindExec:
		return DescribeExec(a)
	}
	if it, ok := s.lookup(a.Item); ok {
		return it.Label
	}
	return a.Item
}

// Deck lista as ações aprovadas de todos os aparelhos, sem repetir as iguais.
func (s *Service) Deck() []DeckEntry {
	seen := map[string]bool{}
	out := []DeckEntry{}
	for _, a := range s.reg.All() {
		e := DeckEntry{ID: a.ID, Device: a.Device, Kind: a.Kind, Label: s.Label(a)}
		key := a.Kind + "|" + a.Item + "|" + e.Label
		if !a.Approved || a.Rejected || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b DeckEntry) int {
		return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Label, b.Label), strings.Compare(a.ID, b.ID))
	})
	return out
}
