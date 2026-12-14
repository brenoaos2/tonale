package actions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"painelpc/servidor/internal/protocol"
)

// Kinds do microfone: mudo do padrão e troca do microfone padrão.
const (
	KindMicMute = "micmute"
	KindMic     = "mic"
	itemMicMute = "mic:mute"
)

// Mic é um dispositivo de captura.
type Mic struct {
	ID, Name string
	Default  bool
}

// MicBackend fala com a captura de áudio do SO.
type MicBackend interface {
	Mics() ([]Mic, error)
	SetDefaultMic(id string) error
	MicMuted() (bool, error)
	SetMicMuted(m bool) error
}

// micItem dá ao dispositivo um id curto: o do sistema não vai para o celular.
func micItem(id string) string {
	h := sha256.Sum256([]byte(id))
	return "mic:" + hex.EncodeToString(h[:6])
}

// MicCatalog lista o mudo e um item por microfone.
type MicCatalog struct{ Backend MicBackend }

// Items implementa CatalogProvider.
func (c MicCatalog) Items() []protocol.CatalogItem {
	if c.Backend == nil {
		return nil
	}
	mics, err := c.Backend.Mics()
	if err != nil || len(mics) == 0 {
		return nil
	}
	out := []protocol.CatalogItem{{Item: itemMicMute, Label: "Microfone mudo", Kind: KindMicMute, Icon: "mic_off", Available: true}}
	for _, m := range mics {
		out = append(out, protocol.CatalogItem{Item: micItem(m.ID), Label: m.Name, Kind: KindMic, Icon: "mic", Available: true})
	}
	return out
}

// MicMuteExecutor alterna o mudo do microfone padrão.
type MicMuteExecutor struct{ Backend MicBackend }

// Kind implementa Executor.
func (MicMuteExecutor) Kind() string { return KindMicMute }

// Run implementa Executor.
func (x MicMuteExecutor) Run(context.Context, Action, *float64, bool) error {
	if x.Backend == nil {
		return ErrUnavailable
	}
	m, err := x.Backend.MicMuted()
	if err != nil {
		return err
	}
	return x.Backend.SetMicMuted(!m)
}

// State implementa Executor.
func (x MicMuteExecutor) State(Action) (protocol.State, bool) {
	if x.Backend == nil {
		return protocol.State{}, false
	}
	m, err := x.Backend.MicMuted()
	return protocol.State{Active: m}, err == nil
}

// MicExecutor torna um microfone o padrão.
type MicExecutor struct{ Backend MicBackend }

// Kind implementa Executor.
func (MicExecutor) Kind() string { return KindMic }

func (x MicExecutor) find(item string) (Mic, bool) {
	if x.Backend == nil {
		return Mic{}, false
	}
	mics, err := x.Backend.Mics()
	if err != nil {
		return Mic{}, false
	}
	for _, m := range mics {
		if micItem(m.ID) == item {
			return m, true
		}
	}
	return Mic{}, false
}

// Run implementa Executor.
func (x MicExecutor) Run(_ context.Context, a Action, _ *float64, _ bool) error {
	m, ok := x.find(a.Item)
	if !ok {
		return ErrUnavailable
	}
	return x.Backend.SetDefaultMic(m.ID)
}

// State implementa Executor: active = é o microfone em uso.
func (x MicExecutor) State(a Action) (protocol.State, bool) {
	m, ok := x.find(a.Item)
	return protocol.State{Active: m.Default}, ok
}
