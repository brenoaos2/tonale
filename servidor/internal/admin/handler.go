// Package admin serve a página local de administração (só loopback).
package admin

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/apkserve"
	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/pairing"
)

//go:embed static
var staticFS embed.FS

const (
	defaultTokenTTL = 5 * time.Minute
	maxBody         = 4 << 10
	qrPixels        = 360
)

// APKServer é o servidor de download do APK (apkserve.Server).
type APKServer interface {
	Available() bool
	Start(host string) (apkserve.Info, error)
}

// Deps reúne o que a página administra.
type Deps struct {
	Pairing         *pairing.Pairing
	Approvals       *actions.Approvals
	APK             APKServer
	Fingerprint     string                  // SHA-256 do certificado do transporte (vai no QR)
	Port            int                     // porta TLS do transporte (vai no QR)
	BootstrapSecret string                  // segredo do arquivo 0600: só prova quem pode pedir código de login
	Clock           clock.Clock             // nil = relógio real
	TokenTTL        time.Duration           // validade do token do QR; 0 = 5 min
	Interfaces      func() ([]Iface, error) // nil = ListInterfaces
	Metrics         Metrics                 // painel no navegador; nil = indisponível
	Deck            Deck                    // stream deck no navegador; nil = vazio
	Online          func(string) bool       // aparelho conectado agora; nil = nenhum
	Presets         *actions.Presets        // atalhos salvos; nil = sem a tela
	Extension       Extension               // extensão do navegador; nil = sem a opção
}

type handler struct {
	d   Deps
	ses *sessions
	mu  sync.Mutex
	sel string // IP escolhido
}

// NewHandler monta o handler da página de administração.
func NewHandler(d Deps) http.Handler {
	if d.TokenTTL <= 0 {
		d.TokenTTL = defaultTokenTTL
	}
	if d.Interfaces == nil {
		d.Interfaces = ListInterfaces
	}
	if d.Clock == nil {
		d.Clock = clock.Real{}
	}
	h := &handler{d: d, ses: newSessions(d.Clock)}
	mux := http.NewServeMux()
	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /api/login-code", h.loginCode)
	mux.HandleFunc("POST /api/qr", h.auth(h.qr))
	mux.HandleFunc("GET /api/interfaces", h.auth(h.interfaces))
	mux.HandleFunc("POST /api/interface", h.auth(h.chooseInterface))
	mux.HandleFunc("GET /api/devices", h.auth(h.devices))
	mux.HandleFunc("GET /api/summary", h.auth(h.summary))
	h.presetRoutes(mux)
	h.extensionRoutes(mux)
	mux.HandleFunc("DELETE /api/devices/{id}", h.auth(h.revoke))
	mux.HandleFunc("POST /api/devices/{id}/name", h.auth(h.rename))
	mux.HandleFunc("GET /api/approvals", h.auth(h.approvals))
	mux.HandleFunc("POST /api/approvals/{id}/approve", h.auth(h.decide(true)))
	mux.HandleFunc("POST /api/approvals/{id}/reject", h.auth(h.decide(false)))
	mux.HandleFunc("POST /api/free-command", h.auth(h.freeCommand))
	mux.HandleFunc("POST /api/apk", h.auth(h.apk))
	mux.HandleFunc("GET /api/metrics", h.auth(h.stream))
	mux.HandleFunc("GET /api/deck", h.auth(h.deck))
	mux.HandleFunc("POST /api/deck/run", h.auth(h.deckRun))
	return guard(mux)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo JSON inválido")
		return false
	}
	return true
}

func (h *handler) authed(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	return err == nil && h.ses.valid(c.Value)
}

func (h *handler) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.authed(r) {
			writeErr(w, http.StatusUnauthorized, "sessão ausente; rode painel-pc open")
			return
		}
		next(w, r)
	}
}

// login troca o código de uso único por uma sessão em cookie e redireciona para / (sem token na URL).
func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	tok, ok := h.ses.redeem(in.Code)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "código inválido, expirado ou já usado")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: tok, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// pickIP devolve o IP escolhido, ou o primeiro da lista ordenada.
func (h *handler) pickIP() (string, error) {
	list, err := h.d.Interfaces()
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, i := range list {
		if i.IP == h.sel {
			return i.IP, nil
		}
	}
	if len(list) == 0 {
		return "", errors.New("nenhuma interface de rede encontrada")
	}
	return list[0].IP, nil
}

func pngDataURI(content string) (string, error) {
	png, err := qrcode.Encode(content, qrcode.Medium, qrPixels)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// qr gera um NOVO token de pareamento (o anterior deixa de valer).
func (h *handler) qr(w http.ResponseWriter, _ *http.Request) {
	ip, err := h.pickIP()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	tok := h.d.Pairing.NewToken(h.d.TokenTTL)
	payload := pairing.QRPayload(ip, h.d.Port, tok, h.d.Fingerprint)
	img, err := pngDataURI(payload)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "falha ao gerar o QR")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"payload": payload, "png": img, "host": ip, "port": h.d.Port,
		"expiresInSeconds": int(h.d.TokenTTL.Seconds()),
	})
}

func (h *handler) interfaces(w http.ResponseWriter, _ *http.Request) {
	list, err := h.d.Interfaces()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	cur, _ := h.pickIP()
	writeJSON(w, http.StatusOK, map[string]any{"interfaces": list, "selected": cur})
}

func (h *handler) chooseInterface(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IP string `json:"ip"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	list, err := h.d.Interfaces()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, i := range list {
		if i.IP == in.IP {
			h.mu.Lock()
			h.sel = in.IP
			h.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]string{"selected": in.IP})
			return
		}
	}
	writeErr(w, http.StatusBadRequest, "IP não pertence a uma interface local")
}

func (h *handler) devices(w http.ResponseWriter, _ *http.Request) {
	out := []deviceView{}
	for _, d := range h.d.Pairing.Devices() {
		out = append(out, h.viewDevice(d))
	}
	writeJSON(w, http.StatusOK, out)
}

type deviceView struct {
	pairing.Device
	Connected bool `json:"connected"`
	Buttons   int  `json:"buttons"`
}

func (h *handler) viewDevice(d pairing.Device) deviceView {
	v := deviceView{Device: d}
	if h.d.Online != nil {
		v.Connected = h.d.Online(d.ID)
	}
	if h.d.Deck != nil {
		v.Buttons = h.d.Deck.Buttons(d.ID)
	}
	return v
}

// summary: o que a tela inicial mostra além dos aparelhos.
func (h *handler) summary(w http.ResponseWriter, _ *http.Request) {
	ip, _ := h.pickIP()
	writeJSON(w, http.StatusOK, map[string]any{"ip": ip, "apk": h.d.APK != nil && h.d.APK.Available()})
}

func (h *handler) revoke(w http.ResponseWriter, r *http.Request) {
	if err := h.d.Pairing.Revoke(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, "revogado só em memória; falha ao gravar: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) rename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	err := h.d.Pairing.Rename(r.PathValue("id"), in.Name)
	switch {
	case errors.Is(err, pairing.ErrUnknownDevice):
		writeErr(w, http.StatusNotFound, err.Error())
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "falha ao gravar o nome")
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

type approvalView struct {
	ID          string            `json:"id"`
	Device      string            `json:"device"`
	DeviceName  string            `json:"deviceName"`
	Kind        string            `json:"kind"`
	Item        string            `json:"item"`
	Label       string            `json:"label,omitempty"`
	Params      map[string]string `json:"params,omitempty"`
	Description string            `json:"description,omitempty"`
}

func (h *handler) deviceNames() map[string]string {
	m := map[string]string{}
	for _, d := range h.d.Pairing.Devices() {
		m[d.ID] = d.Label()
	}
	return m
}

func toView(a actions.Action, names map[string]string) approvalView {
	v := approvalView{ID: a.ID, Device: a.Device, DeviceName: names[a.Device], Kind: a.Kind, Item: a.Item, Params: a.Params}
	if a.Kind == actions.KindExec {
		v.Description = actions.DescribeExec(a)
	}
	return v
}

func (h *handler) approvals(w http.ResponseWriter, _ *http.Request) {
	names := h.deviceNames()
	out := []approvalView{}
	for _, a := range h.d.Approvals.Pending() {
		v := toView(a, names)
		if h.d.Deck != nil {
			v.Label = h.d.Deck.Label(a)
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"pending": out, "allowFree": h.d.Approvals.AllowFree()})
}

func (h *handler) decide(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var err error
		if approve {
			err = h.d.Approvals.Approve(id)
		} else {
			err = h.d.Approvals.Reject(id)
		}
		if err != nil {
			code := http.StatusConflict
			if errors.Is(err, actions.ErrNotFound) {
				code = http.StatusNotFound
			}
			writeErr(w, code, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func (h *handler) freeCommand(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
		Confirm bool `json:"confirm"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Enabled && !in.Confirm {
		writeErr(w, http.StatusBadRequest, "ligar o comando livre exige confirm:true")
		return
	}
	h.d.Approvals.SetAllowFree(in.Enabled)
	writeJSON(w, http.StatusOK, map[string]bool{"allowFree": in.Enabled})
}

func (h *handler) apk(w http.ResponseWriter, _ *http.Request) {
	if h.d.APK == nil || !h.d.APK.Available() {
		writeErr(w, http.StatusNotFound, apkserve.ErrNotFound.Error())
		return
	}
	ip, err := h.pickIP()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	info, err := h.d.APK.Start(ip)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	img := "data:image/png;base64," + base64.StdEncoding.EncodeToString(info.PNG)
	writeJSON(w, http.StatusOK, map[string]any{"url": info.URL, "png": img, "expiresAt": info.ExpiresAt})
}
