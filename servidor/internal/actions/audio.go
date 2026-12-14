package actions

import (
	"context"
	"math"

	"painelpc/servidor/internal/protocol"
)

// Itens do catálogo de áudio.
const (
	ItemAudioVolume    = "audio:volume"
	ItemAudioMute      = "audio:mute"
	ItemAudioAppVolume = "audio:appvolume"
)

// Volume em porcentagem.
const (
	MinVolume = 0.0
	MaxVolume = 100.0
)

// maxSessions limita as sessões de áudio lidas (defesa contra enumeração gigante).
const maxSessions = 256

// AudioSession é uma sessão de áudio de um app. Proc é o nome do executável já
// normalizado (procKey); Volume vai de 0 a 100.
type AudioSession struct {
	Proc   string
	Volume float64
}

// AudioBackend fala com o áudio do SO. Devolve ErrUnavailable sem dispositivo de áudio.
type AudioBackend interface {
	Available() bool
	Volume() (float64, error)
	SetVolume(v float64) error
	Muted() (bool, error)
	SetMuted(m bool) error
	Sessions() ([]AudioSession, error)
	SetSessionVolume(proc string, v float64) error
}

// clampVolume limita ao intervalo 0 a 100; NaN é inválido.
func clampVolume(arg *float64) (float64, error) {
	if arg == nil || math.IsNaN(*arg) {
		return 0, ErrInvalid
	}
	return math.Min(MaxVolume, math.Max(MinVolume, *arg)), nil
}

// masterState lê {mudo, volume} do dispositivo padrão.
func masterState(b AudioBackend) (protocol.State, bool) {
	if !b.Available() {
		return protocol.State{}, false
	}
	vol, err := b.Volume()
	if err != nil {
		return protocol.State{}, false
	}
	muted, err := b.Muted()
	if err != nil {
		return protocol.State{}, false
	}
	return protocol.State{Active: muted, Value: &vol}, true
}

// VolumeExecutor implementa o kind volume (arg 0 a 100).
type VolumeExecutor struct{ Backend AudioBackend }

// Kind implementa Executor.
func (VolumeExecutor) Kind() string { return KindVolume }

// Run implementa Executor.
func (x VolumeExecutor) Run(_ context.Context, _ Action, arg *float64, _ bool) error {
	v, err := clampVolume(arg)
	if err != nil {
		return err
	}
	if !x.Backend.Available() {
		return ErrUnavailable
	}
	return x.Backend.SetVolume(v)
}

// State implementa Executor.
func (x VolumeExecutor) State(Action) (protocol.State, bool) { return masterState(x.Backend) }

// MuteExecutor implementa o kind mute (alterna).
type MuteExecutor struct{ Backend AudioBackend }

// Kind implementa Executor.
func (MuteExecutor) Kind() string { return KindMute }

// Run implementa Executor.
func (x MuteExecutor) Run(context.Context, Action, *float64, bool) error {
	if !x.Backend.Available() {
		return ErrUnavailable
	}
	m, err := x.Backend.Muted()
	if err != nil {
		return err
	}
	return x.Backend.SetMuted(!m)
}

// State implementa Executor.
func (x MuteExecutor) State(Action) (protocol.State, bool) { return masterState(x.Backend) }

// AppVolumeExecutor implementa o kind appvolume: o app vem do ID do catálogo (params["app"]).
type AppVolumeExecutor struct {
	Backend AudioBackend
	Index   AppIndex
	Procs   ProcessLister // para os apps empacotados
}

// Kind implementa Executor.
func (AppVolumeExecutor) Kind() string { return KindAppVolume }

// sessionsOf devolve as sessões de áudio do app; vazio = sem sessão.
func (x AppVolumeExecutor) sessionsOf(a Action) ([]AudioSession, error) {
	e, ok := x.Index.Lookup(a.Params[paramApp])
	if !ok || !x.Backend.Available() {
		return nil, ErrUnavailable
	}
	all, err := x.Backend.Sessions()
	if err != nil {
		return nil, err
	}
	return sessionsFor(x.named(e), all), nil
}

// named completa os nomes de processo do app empacotado com os que ele usa agora.
func (x AppVolumeExecutor) named(e AppEntry) AppEntry {
	if e.AUMID == "" || x.Procs == nil {
		return e
	}
	if procs, err := x.Procs.List(); err == nil {
		e.ProcNames = procNamesOf(procs, e)
	}
	return e
}

func sessionsFor(e AppEntry, all []AudioSession) []AudioSession {
	var out []AudioSession
	for _, s := range all {
		if hasProc(e, s.Proc) {
			out = append(out, s)
		}
	}
	return out
}

func hasProc(e AppEntry, proc string) bool {
	for _, n := range e.ProcNames {
		if n == proc {
			return true
		}
	}
	return false
}

// Run implementa Executor.
func (x AppVolumeExecutor) Run(_ context.Context, a Action, arg *float64, _ bool) error {
	v, err := clampVolume(arg)
	if err != nil {
		return err
	}
	ss, err := x.sessionsOf(a)
	if err != nil {
		return err
	}
	if len(ss) == 0 {
		return ErrUnavailable
	}
	for _, s := range ss {
		if err := x.Backend.SetSessionVolume(s.Proc, v); err != nil {
			return err
		}
	}
	return nil
}

// State implementa Executor: indisponível se o app não tem sessão de áudio.
func (x AppVolumeExecutor) State(a Action) (protocol.State, bool) {
	ss, err := x.sessionsOf(a)
	if err != nil || len(ss) == 0 {
		return protocol.State{}, false
	}
	v := ss[0].Volume
	return protocol.State{Value: &v}, true
}

// AudioCatalog é o CatalogProvider do áudio. Apps/Index (opcionais) servem para
// ActiveApps, a lista de apps com sessão de áudio para o seletor do appvolume.
type AudioCatalog struct {
	Backend AudioBackend
	Apps    CatalogProvider
	Index   AppIndex
}

// Items implementa CatalogProvider.
func (c AudioCatalog) Items() []protocol.CatalogItem {
	ok := c.Backend.Available()
	return []protocol.CatalogItem{
		{Item: ItemAudioVolume, Label: "Volume", Kind: KindVolume, Icon: "volume_up", Available: ok},
		{Item: ItemAudioMute, Label: "Mudo", Kind: KindMute, Icon: "volume_off", Available: ok},
		{Item: ItemAudioAppVolume, Label: "Volume de um app", Kind: KindAppVolume, Icon: "tune", Available: ok},
	}
}

// ActiveApps lista os apps do catálogo que têm sessão de áudio agora; o ID de cada
// um (Item) é o valor de params["app"] do appvolume.
func (c AudioCatalog) ActiveApps() []protocol.CatalogItem {
	if c.Apps == nil || c.Index == nil || !c.Backend.Available() {
		return nil
	}
	all, err := c.Backend.Sessions()
	if err != nil || len(all) == 0 {
		return nil
	}
	var out []protocol.CatalogItem
	for _, it := range c.Apps.Items() {
		if e, ok := c.Index.Lookup(it.Item); ok && len(sessionsFor(e, all)) > 0 {
			out = append(out, it)
		}
	}
	return out
}
