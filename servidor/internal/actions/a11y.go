package actions

import (
	"context"

	"painelpc/servidor/internal/protocol"
)

// KindA11y são os recursos de acessibilidade do Windows.
const KindA11y = "a11y"

// a11yFeature liga e desliga pelos atalhos oficiais do Windows; o estado vem
// do processo do recurso.
type a11yFeature struct {
	item, label, proc, on, off string
}

var a11yFeatures = []a11yFeature{
	{"a11y:magnifier", "Lupa", "magnify", "win+plus", "win+esc"},
	{"a11y:osk", "Teclado virtual", "osk", "ctrl+win+o", "ctrl+win+o"},
	{"a11y:narrator", "Narrador", "narrator", "ctrl+win+enter", "ctrl+win+enter"},
	{"a11y:captions", "Legendas ao vivo", "livecaptions", "ctrl+win+l", "ctrl+win+l"},
}

// A11yCatalog lista os recursos (só registrado no Windows).
type A11yCatalog struct{}

// Items implementa CatalogProvider.
func (A11yCatalog) Items() []protocol.CatalogItem {
	out := make([]protocol.CatalogItem, 0, len(a11yFeatures))
	for _, f := range a11yFeatures {
		out = append(out, protocol.CatalogItem{Item: f.item, Label: f.label, Kind: KindA11y, Icon: "accessibility", Available: true})
	}
	return out
}

// A11yExecutor implementa o kind a11y.
type A11yExecutor struct {
	Keys  HotkeyBackend
	Procs ProcessLister
}

// Kind implementa Executor.
func (A11yExecutor) Kind() string { return KindA11y }

func (x A11yExecutor) find(item string) (a11yFeature, bool, error) {
	for _, f := range a11yFeatures {
		if f.item != item {
			continue
		}
		procs, err := x.Procs.List()
		if err != nil {
			return f, false, err
		}
		for _, p := range procs {
			if procKey(p.Name) == f.proc {
				return f, true, nil
			}
		}
		return f, false, nil
	}
	return a11yFeature{}, false, ErrUnavailable
}

// Run implementa Executor.
func (x A11yExecutor) Run(_ context.Context, a Action, _ *float64, _ bool) error {
	f, running, err := x.find(a.Item)
	if err != nil {
		return err
	}
	keys := f.on
	if running {
		keys = f.off
	}
	combo, err := ParseHotkey(keys)
	if err != nil {
		return err
	}
	return x.Keys.Press(combo)
}

// State implementa Executor.
func (x A11yExecutor) State(a Action) (protocol.State, bool) {
	_, running, err := x.find(a.Item)
	return protocol.State{Active: running}, err == nil
}
