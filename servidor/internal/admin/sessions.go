package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"painelpc/servidor/internal/clock"
)

const (
	loginCodeTTL = 60 * time.Second
	sessionTTL   = 8 * time.Hour
)

// sessions guarda códigos de login de uso único e sessões, só no servidor.
type sessions struct {
	clk   clock.Clock
	mu    sync.Mutex
	codes map[string]time.Time
	sess  map[string]time.Time
}

func newSessions(clk clock.Clock) *sessions {
	return &sessions{clk: clk, codes: map[string]time.Time{}, sess: map[string]time.Time{}}
}

func (s *sessions) newCode() (string, error) {
	c, err := NewSessionToken()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clk.Now()
	for k, exp := range s.codes {
		if !now.Before(exp) {
			delete(s.codes, k)
		}
	}
	s.codes[c] = now.Add(loginCodeTTL)
	return c, nil
}

// redeem consome o código (uso único) e emite uma sessão nova.
func (s *sessions) redeem(code string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.codes[code]
	delete(s.codes, code)
	if !ok || !s.clk.Now().Before(exp) {
		return "", false
	}
	tok, err := NewSessionToken()
	if err != nil {
		return "", false
	}
	s.sess[tok] = s.clk.Now().Add(sessionTTL)
	return tok, true
}

func (s *sessions) valid(tok string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sess[tok]
	if !ok {
		return false
	}
	if !s.clk.Now().Before(exp) {
		delete(s.sess, tok)
		return false
	}
	return true
}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// loginCode entrega um código de uso único a quem prova o segredo de bootstrap.
func (h *handler) loginCode(w http.ResponseWriter, r *http.Request) {
	if !tokenEqual(bearer(r), h.d.BootstrapSecret) {
		writeErr(w, http.StatusUnauthorized, "segredo inválido")
		return
	}
	c, err := h.ses.newCode()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "sem entropia")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": c, "expiresInSeconds": int(loginCodeTTL.Seconds())})
}

// RequestLoginCode pede ao servidor local (baseURL, ex. http://127.0.0.1:7777)
// um código de login de uso único, provando o segredo de bootstrap.
func RequestLoginCode(baseURL, secret string) (string, error) {
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/login-code", strings.NewReader("{}"))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", baseURL)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != http.StatusOK || out.Code == "" {
		return "", fmt.Errorf("login-code: %d %s", resp.StatusCode, out.Error)
	}
	return out.Code, nil
}
