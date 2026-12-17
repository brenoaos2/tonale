package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"painelpc/servidor/internal/speedtest"
)

// pathSpeed: POST roda o teste de velocidade; GET devolve o último resultado.
const pathSpeed = "/app/speedtest"

// SpeedTester mede a internet do computador.
type SpeedTester interface {
	Run(ctx context.Context) (speedtest.Result, error)
	Last() (speedtest.Result, bool)
}

func (s *Server) serveSpeed(w http.ResponseWriter, r *http.Request) {
	if s.deps.Speed == nil {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		last, ok := s.deps.Speed.Last()
		if !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeSpeed(w, last)
	case http.MethodPost:
		res, err := s.deps.Speed.Run(r.Context())
		switch {
		case errors.Is(err, speedtest.ErrBusy):
			http.Error(w, err.Error(), http.StatusConflict)
		case err != nil:
			http.Error(w, "teste falhou", http.StatusBadGateway)
		default:
			writeSpeed(w, res)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func writeSpeed(w http.ResponseWriter, res speedtest.Result) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
