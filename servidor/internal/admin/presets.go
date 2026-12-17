package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"painelpc/servidor/internal/actions"
)

// Atalhos salvos: criados aqui, no computador, e usados no app.

func (h *handler) presetRoutes(mux *http.ServeMux) {
	if h.d.Presets == nil {
		return
	}
	mux.HandleFunc("GET /api/presets", h.auth(h.presets))
	mux.HandleFunc("POST /api/presets", h.auth(h.addPreset))
	mux.HandleFunc("DELETE /api/presets/{id}", h.auth(h.deletePreset))
}

func (h *handler) presets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, append([]actions.Preset{}, h.d.Presets.List()...))
}

// addPreset recebe `text`: a combinação, o endereço ou o comando com um
// argumento por linha (nunca uma linha de shell).
func (h *handler) addPreset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	err := h.d.Presets.Add(actions.Preset{Name: in.Name, Kind: in.Kind, Value: presetValue(in.Kind, in.Text)})
	switch {
	case errors.Is(err, actions.ErrPresetLimit):
		writeErr(w, http.StatusConflict, err.Error())
	case err != nil:
		writeErr(w, http.StatusBadRequest, "confira o nome e o conteúdo do atalho")
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func presetValue(kind, text string) string {
	if kind != actions.KindExec {
		return strings.TrimSpace(text)
	}
	argv := []string{}
	for line := range strings.Lines(text) {
		if arg := strings.TrimSpace(line); arg != "" {
			argv = append(argv, arg)
		}
	}
	b, _ := json.Marshal(argv)
	return string(b)
}

func (h *handler) deletePreset(w http.ResponseWriter, r *http.Request) {
	if err := h.d.Presets.Delete(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, "atalho não encontrado")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
