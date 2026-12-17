package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/metrics"
	"painelpc/servidor/internal/protocol"
)

// Metrics é o amostrador compartilhado com o transporte (metrics.Sampler).
type Metrics interface {
	Subscribe(id string, hz float64) <-chan metrics.Snapshot
	Unsubscribe(id string)
}

// Deck executa as ações já aprovadas (actions.Service).
type Deck interface {
	Deck() []actions.DeckEntry
	Label(actions.Action) string
	Buttons(deviceID string) int
	Run(ctx context.Context, deviceID, id, arg string, force bool) protocol.RunRes
}

const panelHz = 1

// stream envia as métricas por SSE e cancela a assinatura quando a página fecha.
func (h *handler) stream(w http.ResponseWriter, r *http.Request) {
	if h.d.Metrics == nil {
		writeErr(w, http.StatusServiceUnavailable, "métricas indisponíveis")
		return
	}
	id, err := NewSessionToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "falha ao abrir o painel")
		return
	}
	id = "admin:" + id
	ch := h.d.Metrics.Subscribe(id, panelHz)
	defer h.d.Metrics.Unsubscribe(id)
	w.Header().Set("Content-Type", "text/event-stream")
	out := http.NewResponseController(w)
	for {
		select {
		case <-r.Context().Done():
			return
		case snap := <-ch:
			if !sendEvent(w, out, snap) {
				return
			}
		}
	}
}

func sendEvent(w http.ResponseWriter, out *http.ResponseController, v any) bool {
	b, err := json.Marshal(v)
	if err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
		return false
	}
	return out.Flush() == nil
}

func (h *handler) deck(w http.ResponseWriter, _ *http.Request) {
	list := []actions.DeckEntry{}
	if h.d.Deck != nil {
		list = h.d.Deck.Deck()
	}
	writeJSON(w, http.StatusOK, list)
}

// deckRun só executa o que está no deck; Run mantém as regras de aprovação.
func (h *handler) deckRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if h.d.Deck != nil {
		for _, e := range h.d.Deck.Deck() {
			if e.ID == in.ID {
				writeJSON(w, http.StatusOK, h.d.Deck.Run(r.Context(), e.Device, e.ID, "", false))
				return
			}
		}
	}
	writeErr(w, http.StatusNotFound, actions.ErrNotFound.Error())
}
