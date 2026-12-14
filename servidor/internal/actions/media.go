package actions

import (
	"context"

	"painelpc/servidor/internal/protocol"
)

// MediaCmd é um comando de mídia.
type MediaCmd string

// Comandos de mídia.
const (
	MediaPlayPause MediaCmd = "playpause"
	MediaNext      MediaCmd = "next"
	MediaPrev      MediaCmd = "prev"
)

// Itens do catálogo de mídia.
const (
	ItemMediaPlayPause = "media:playpause"
	ItemMediaNext      = "media:next"
	ItemMediaPrev      = "media:prev"
)

var mediaItems = map[string]MediaCmd{
	ItemMediaPlayPause: MediaPlayPause,
	ItemMediaNext:      MediaNext,
	ItemMediaPrev:      MediaPrev,
}

// MediaBackend envia o comando ao SO. Devolve ErrUnavailable sem player/sessão.
type MediaBackend interface {
	Send(cmd MediaCmd) error
	Available() bool
}

// MediaExecutor implementa o kind media.
type MediaExecutor struct{ Backend MediaBackend }

// Kind implementa Executor.
func (MediaExecutor) Kind() string { return KindMedia }

// Run implementa Executor.
func (m MediaExecutor) Run(_ context.Context, a Action, _ *float64, _ bool) error {
	cmd, ok := mediaItems[a.Item]
	if !ok {
		return ErrUnavailable
	}
	return m.Backend.Send(cmd)
}

// State implementa Executor.
func (m MediaExecutor) State(a Action) (protocol.State, bool) {
	if _, ok := mediaItems[a.Item]; !ok {
		return protocol.State{}, false
	}
	return protocol.State{}, m.Backend.Available()
}

// MediaCatalog é o CatalogProvider das teclas de mídia.
type MediaCatalog struct{}

// Items implementa CatalogProvider.
func (MediaCatalog) Items() []protocol.CatalogItem {
	return []protocol.CatalogItem{
		{Item: ItemMediaPlayPause, Label: "Play/Pausa", Kind: KindMedia, Icon: "play_pause", Available: true},
		{Item: ItemMediaNext, Label: "Próxima faixa", Kind: KindMedia, Icon: "skip_next", Available: true},
		{Item: ItemMediaPrev, Label: "Faixa anterior", Kind: KindMedia, Icon: "skip_previous", Available: true},
	}
}

// CombineCatalogs junta providers (apps, mídia, áudio...).
type CombineCatalogs []CatalogProvider

// Items implementa CatalogProvider.
func (c CombineCatalogs) Items() []protocol.CatalogItem {
	var out []protocol.CatalogItem
	for _, p := range c {
		out = append(out, p.Items()...)
	}
	return out
}
