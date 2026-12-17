package admin

import (
	"net"
	"net/http"
	"strconv"
)

// Extension grava a extensão do navegador no computador e diz se ela ligou.
type Extension interface {
	Install(port int) error
	Installed() bool
	Connected() int
	Dir() string
}

func (h *handler) extensionRoutes(mux *http.ServeMux) {
	if h.d.Extension == nil {
		return
	}
	mux.HandleFunc("GET /api/extension", h.auth(h.extension))
	mux.HandleFunc("POST /api/extension", h.auth(h.installExtension))
}

func (h *handler) extension(w http.ResponseWriter, _ *http.Request) {
	e := h.d.Extension
	writeJSON(w, http.StatusOK, map[string]any{"installed": e.Installed(), "connected": e.Connected(), "dir": e.Dir()})
}

// installExtension usa a porta em que a própria página foi aberta.
func (h *handler) installExtension(w http.ResponseWriter, r *http.Request) {
	_, p, err := net.SplitHostPort(r.Host)
	port, convErr := strconv.Atoi(p)
	if err != nil || convErr != nil || h.d.Extension.Install(port) != nil {
		writeErr(w, http.StatusInternalServerError, "não consegui gravar a extensão")
		return
	}
	h.extension(w, r)
}
