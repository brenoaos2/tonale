package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/metrics"
	"painelpc/servidor/internal/pairing"
	"painelpc/servidor/internal/protocol"
)

type fakeMetrics struct {
	ch           chan metrics.Snapshot
	subbed, gone string
}

func (f *fakeMetrics) Subscribe(id string, _ float64) <-chan metrics.Snapshot {
	f.subbed = id
	return f.ch
}
func (f *fakeMetrics) Unsubscribe(id string) { f.gone = id }

type fakeDeck struct{ ran []string }

func (f *fakeDeck) Deck() []actions.DeckEntry {
	return []actions.DeckEntry{{ID: "a1", Device: "d1", Label: "Firefox", Kind: "app"}}
}
func (f *fakeDeck) Buttons(string) int          { return 3 }
func (f *fakeDeck) Label(actions.Action) string { return "" }
func (f *fakeDeck) Run(_ context.Context, device, id, _ string, _ bool) protocol.RunRes {
	f.ran = append(f.ran, device+"/"+id)
	return protocol.RunRes{ID: id, OK: true}
}

func TestPanelRoutesNeedSession(t *testing.T) {
	r := newRig(t)
	for _, path := range []string{"/api/metrics", "/api/deck"} {
		if w := r.do(req{method: "GET", path: path}); w.Code != http.StatusUnauthorized {
			t.Fatalf("%s = %d", path, w.Code)
		}
	}
	if w := r.do(req{method: "POST", path: "/api/deck/run", body: `{"id":"a1"}`, origin: "http://127.0.0.1:7777", ctype: "application/json"}); w.Code != http.StatusUnauthorized {
		t.Fatalf("run = %d", w.Code)
	}
}

func TestDeckRunOnlyRunsListedActions(t *testing.T) {
	deck := &fakeDeck{}
	h := &handler{d: Deps{Deck: deck}}
	run := func(body string) int {
		w := httptest.NewRecorder()
		h.deckRun(w, httptest.NewRequest("POST", "/api/deck/run", strings.NewReader(body)))
		return w.Code
	}
	if run(`{"id":"outra"}`) != http.StatusNotFound || len(deck.ran) != 0 {
		t.Fatal("ação fora do deck não pode rodar")
	}
	if run(`{"id":"a1"}`) != http.StatusOK || len(deck.ran) != 1 || deck.ran[0] != "d1/a1" {
		t.Fatalf("ran = %v", deck.ran)
	}
}

func TestStreamUnsubscribesWhenPageCloses(t *testing.T) {
	m := &fakeMetrics{ch: make(chan metrics.Snapshot, 1)}
	h := &handler{d: Deps{Metrics: m}}
	ctx, cancel := context.WithCancel(context.Background())
	w := httptest.NewRecorder()
	done := make(chan struct{})
	m.ch <- metrics.Snapshot{T: "metrics"}
	go func() {
		defer close(done)
		h.stream(w, httptest.NewRequest("GET", "/api/metrics", nil).WithContext(ctx))
	}()
	for len(m.ch) > 0 {
	}
	cancel()
	<-done
	if m.subbed == "" || m.gone != m.subbed || !strings.HasPrefix(w.Body.String(), `data: {"t":"metrics"`) {
		t.Fatalf("sub=%q gone=%q body=%q", m.subbed, m.gone, w.Body.String())
	}
}

func TestDevicesViewShowsConnectionAndButtons(t *testing.T) {
	h := &handler{d: Deps{Deck: &fakeDeck{}, Online: func(id string) bool { return id == "d1" }}}
	got := h.viewDevice(pairing.Device{ID: "d1"})
	if !got.Connected || got.Buttons != 3 || h.viewDevice(pairing.Device{ID: "d2"}).Connected {
		t.Fatalf("got %+v", got)
	}
}
