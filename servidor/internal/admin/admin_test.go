package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/goleak"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/pairing"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

const secret = "0123456789abcdef0123456789abcdef"

type rig struct {
	t    *testing.T
	h    http.Handler
	pair *pairing.Pairing
	reg  *actions.FileRegistry
	appr *actions.Approvals
	clk  *clock.Fake
	sess string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	clk := clock.NewFake(time.Unix(1000, 0))
	p, err := pairing.New(t.TempDir(), clk)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := actions.NewFileRegistry(filepath.Join(t.TempDir(), "a.json"))
	if err != nil {
		t.Fatal(err)
	}
	ap := actions.NewApprovals(reg)
	h := NewHandler(Deps{
		Pairing: p, Approvals: ap, Fingerprint: "abc", Port: 8443, BootstrapSecret: secret, Clock: clk,
		Interfaces: func() ([]Iface, error) {
			return []Iface{{Name: "eth0", IP: "192.168.1.10"}, {Name: "tailscale0", IP: "100.64.0.2", Virtual: true}}, nil
		},
	})
	r := &rig{t: t, h: h, pair: p, reg: reg, appr: ap, clk: clk}
	r.sess = r.login()
	return r
}

func (r *rig) code() *httptest.ResponseRecorder {
	rq := httptest.NewRequest("POST", "http://127.0.0.1:7777/api/login-code", strings.NewReader("{}"))
	rq.Header.Set("Origin", "http://127.0.0.1:7777")
	rq.Header.Set("Content-Type", "application/json")
	rq.Header.Set("Authorization", "Bearer "+secret)
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, rq)
	return w
}

func (r *rig) redeem(code string) *httptest.ResponseRecorder {
	q := post("/login", `{"code":"`+code+`"}`)
	q.cookie = false
	return r.do(q)
}

func (r *rig) login() string {
	var d struct{ Code string }
	_ = json.Unmarshal(r.code().Body.Bytes(), &d)
	cs := r.redeem(d.Code).Result().Cookies()
	if len(cs) != 1 {
		r.t.Fatal("login falhou")
	}
	return cs[0].Value
}

type req struct {
	method, path, host, origin, ctype, body string
	cookie                                  bool
}

func (r *rig) do(q req) *httptest.ResponseRecorder {
	r.t.Helper()
	if q.host == "" {
		q.host = "127.0.0.1:7777"
	}
	rq := httptest.NewRequest(q.method, "http://"+q.host+q.path, strings.NewReader(q.body))
	rq.Host = q.host
	if q.origin != "" {
		rq.Header.Set("Origin", q.origin)
	}
	if q.ctype != "" {
		rq.Header.Set("Content-Type", q.ctype)
	}
	if q.cookie {
		rq.AddCookie(&http.Cookie{Name: sessionCookie, Value: r.sess})
	}
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, rq)
	return w
}

func get(path string) req { return req{method: "GET", path: path, cookie: true} }
func post(path, body string) req {
	return req{method: "POST", path: path, body: body, cookie: true, origin: "http://127.0.0.1:7777", ctype: "application/json"}
}

func TestRejectsNonLoopbackHost(t *testing.T) {
	r := newRig(t)
	for _, h := range []string{"evil.com", "192.168.1.10:7777", "127.0.0.1.evil.com"} {
		q := get("/api/devices")
		q.host = h
		if w := r.do(q); w.Code != 403 {
			t.Fatalf("%s: %d", h, w.Code)
		}
	}
}

func TestAcceptsBracketedIPv6Loopback(t *testing.T) {
	r := newRig(t)
	for _, h := range []string{"[::1]:7777", "[::1]", "localhost:7777", "127.0.0.1"} {
		q := get("/api/devices")
		q.host = h
		if w := r.do(q); w.Code != 200 {
			t.Fatalf("%s: %d", h, w.Code)
		}
	}
}

func TestRejectsForeignOrigin(t *testing.T) {
	r := newRig(t)
	q := post("/api/free-command", `{"enabled":false}`)
	q.origin = "http://evil.com"
	if w := r.do(q); w.Code != 403 {
		t.Fatalf("code %d", w.Code)
	}
}

func TestPostRequiresOriginAndJSON(t *testing.T) {
	r := newRig(t)
	q := post("/api/free-command", `{"enabled":false}`)
	q.origin = ""
	if w := r.do(q); w.Code != 403 {
		t.Fatalf("sem Origin: %d", w.Code)
	}
	q = post("/api/free-command", `{"enabled":false}`)
	q.ctype = "text/plain"
	if w := r.do(q); w.Code != 415 {
		t.Fatalf("text/plain: %d", w.Code)
	}
	q = post("/api/free-command", `{"enabled":false}`)
	q.ctype = ""
	if w := r.do(q); w.Code != 415 {
		t.Fatalf("sem tipo: %d", w.Code)
	}
	q = req{method: "DELETE", path: "/api/devices/x", cookie: true}
	if w := r.do(q); w.Code != 403 {
		t.Fatalf("DELETE sem Origin: %d", w.Code)
	}
	if w := r.do(post("/api/free-command", `{"enabled":false}`)); w.Code != 200 {
		t.Fatalf("válido: %d", w.Code)
	}
}

func TestRequiresSessionToken(t *testing.T) {
	r := newRig(t)
	for _, p := range []string{"/api/devices", "/api/approvals", "/api/interfaces"} {
		q := get(p)
		q.cookie = false
		if w := r.do(q); w.Code != 401 {
			t.Fatalf("%s: %d", p, w.Code)
		}
	}
	q := post("/api/free-command", `{"enabled":false}`)
	q.cookie = false
	if w := r.do(q); w.Code != 401 {
		t.Fatalf("POST: %d", w.Code)
	}
	q = post("/api/qr", "{}")
	q.cookie = false
	if w := r.do(q); w.Code != 401 {
		t.Fatalf("qr: %d", w.Code)
	}
	rq := httptest.NewRequest("GET", "http://127.0.0.1/api/devices", nil)
	rq.AddCookie(&http.Cookie{Name: sessionCookie, Value: "errado"})
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, rq)
	if w.Code != 401 {
		t.Fatalf("cookie errado: %d", w.Code)
	}
}

func TestLoginSetsHttpOnlyCookieAndRedirectsWithoutToken(t *testing.T) {
	r := newRig(t)
	var d struct{ Code string }
	_ = json.Unmarshal(r.code().Body.Bytes(), &d)
	w := r.redeem(d.Code)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatalf("%d %q", w.Code, w.Header().Get("Location"))
	}
	cs := w.Result().Cookies()
	if len(cs) != 1 || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie %+v", cs)
	}
}

func TestLoginCodeSingleUse(t *testing.T) {
	r := newRig(t)
	var d struct{ Code string }
	_ = json.Unmarshal(r.code().Body.Bytes(), &d)
	if w := r.redeem(d.Code); w.Code != 303 {
		t.Fatalf("1o uso: %d", w.Code)
	}
	if w := r.redeem(d.Code); w.Code != 401 || len(w.Result().Cookies()) != 0 {
		t.Fatalf("reuso: %d", w.Code)
	}
	if w := r.redeem("inventado"); w.Code != 401 {
		t.Fatalf("inventado: %d", w.Code)
	}
}

func TestLoginCodeExpires(t *testing.T) {
	r := newRig(t)
	var d struct{ Code string }
	_ = json.Unmarshal(r.code().Body.Bytes(), &d)
	r.clk.Advance(loginCodeTTL + time.Second)
	if w := r.redeem(d.Code); w.Code != 401 {
		t.Fatalf("expirado: %d", w.Code)
	}
}

func TestSessionTokenDiffersFromBootstrapSecret(t *testing.T) {
	r := newRig(t)
	if r.sess == secret || r.sess == "" {
		t.Fatal("sessão igual ao segredo")
	}
	q := get("/api/devices")
	q.cookie = false
	rq := httptest.NewRequest("GET", "http://127.0.0.1:7777/api/devices", nil)
	rq.AddCookie(&http.Cookie{Name: sessionCookie, Value: secret})
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, rq)
	if w.Code != 401 {
		t.Fatalf("segredo como cookie: %d", w.Code)
	}
}

func TestLoginCodeRequiresBearerSecret(t *testing.T) {
	r := newRig(t)
	for _, auth := range []string{"", "Bearer errado", "Bearer "} {
		rq := httptest.NewRequest("POST", "http://127.0.0.1:7777/api/login-code", strings.NewReader("{}"))
		rq.Header.Set("Origin", "http://127.0.0.1:7777")
		rq.Header.Set("Content-Type", "application/json")
		if auth != "" {
			rq.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		r.h.ServeHTTP(w, rq)
		if w.Code != 401 {
			t.Fatalf("%q: %d", auth, w.Code)
		}
	}
	rq := httptest.NewRequest("POST", "http://evil.com/api/login-code", strings.NewReader("{}"))
	rq.Header.Set("Authorization", "Bearer "+secret)
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, rq)
	if w.Code != 403 {
		t.Fatalf("host ruim: %d", w.Code)
	}
}

func TestSessionExpiresAfter8h(t *testing.T) {
	r := newRig(t)
	r.clk.Advance(sessionTTL - time.Minute)
	if w := r.do(get("/api/devices")); w.Code != 200 {
		t.Fatalf("antes: %d", w.Code)
	}
	r.clk.Advance(2 * time.Minute)
	if w := r.do(get("/api/devices")); w.Code != 401 {
		t.Fatalf("depois: %d", w.Code)
	}
}

func TestOldFragmentTokenNoLongerLogsIn(t *testing.T) {
	r := newRig(t)
	q := post("/login", `{"token":"`+secret+`"}`)
	q.cookie = false
	if w := r.do(q); w.Code != 401 || len(w.Result().Cookies()) != 0 {
		t.Fatalf("%d", w.Code)
	}
	q = post("/login", `{"code":"`+secret+`"}`)
	q.cookie = false
	if w := r.do(q); w.Code != 401 {
		t.Fatalf("segredo como código: %d", w.Code)
	}
}

func TestRequestLoginCodeClient(t *testing.T) {
	r := newRig(t)
	srv := httptest.NewServer(r.h)
	defer srv.Close()
	code, err := RequestLoginCode(srv.URL, secret)
	if err != nil || code == "" {
		t.Fatalf("%q %v", code, err)
	}
	if _, err := RequestLoginCode(srv.URL, "errado"); err == nil {
		t.Fatal("aceitou segredo errado")
	}
}

func TestAppJSKeepsPersistentErrorsAndHandles401(t *testing.T) {
	js := newRig(t).do(req{method: "GET", path: "/app.js"}).Body.String()
	for _, want := range []string{`"alerts"`, "status === 401", "clearInterval", "#c=", `"/api/qr"`} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js sem %q", want)
		}
	}
	if strings.Contains(js, "#t=") || strings.Contains(js, `"/login", { token`) {
		t.Fatal("fluxo antigo de token")
	}
}

func TestSecurityHeaders(t *testing.T) {
	w := newRig(t).do(req{method: "GET", path: "/"})
	h := w.Header()
	if w.Code != 200 || !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'; script-src 'self'") ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("%d %v", w.Code, h)
	}
}

func TestFreeCommandNeedsConfirm(t *testing.T) {
	r := newRig(t)
	if w := r.do(post("/api/free-command", `{"enabled":true}`)); w.Code != 400 || r.appr.AllowFree() {
		t.Fatalf("sem confirm: %d", w.Code)
	}
	if w := r.do(post("/api/free-command", `{"enabled":true,"confirm":true}`)); w.Code != 200 || !r.appr.AllowFree() {
		t.Fatalf("com confirm: %d", w.Code)
	}
	if w := r.do(post("/api/free-command", `{"enabled":false}`)); w.Code != 200 || r.appr.AllowFree() {
		t.Fatalf("desligar: %d", w.Code)
	}
}

func pairDevice(t *testing.T, r *rig, name string) (id, cred string) {
	t.Helper()
	tok := r.pair.NewToken(time.Minute)
	cred, err := r.pair.Redeem(tok, name)
	if err != nil {
		t.Fatal(err)
	}
	id, err = r.pair.Authenticate(cred)
	if err != nil {
		t.Fatal(err)
	}
	return id, cred
}

func TestDeviceRevokeKillsCred(t *testing.T) {
	r := newRig(t)
	id, cred := pairDevice(t, r, "Celular")
	q := req{method: "DELETE", path: "/api/devices/" + id, cookie: true, origin: "http://127.0.0.1:7777", ctype: "application/json"}
	if w := r.do(q); w.Code != 200 {
		t.Fatalf("revoke: %d %s", w.Code, w.Body)
	}
	if _, err := r.pair.Authenticate(cred); err == nil {
		t.Fatal("credencial ainda vale")
	}
}

func TestNewQRInvalidatesPreviousToken(t *testing.T) {
	r := newRig(t)
	tokOf := func() string {
		w := r.do(post("/api/qr", "{}"))
		if w.Code != 200 {
			t.Fatalf("qr: %d %s", w.Code, w.Body)
		}
		var d struct{ Payload, PNG, Host string }
		_ = json.Unmarshal(w.Body.Bytes(), &d)
		if !strings.HasPrefix(d.PNG, "data:image/png;base64,") || d.Host != "192.168.1.10" {
			t.Fatalf("resp %+v", d)
		}
		u, err := url.Parse(d.Payload)
		if err != nil || u.Scheme != "painelpc" || u.Query().Get("fp") != "abc" || u.Query().Get("port") != "8443" {
			t.Fatalf("payload %q", d.Payload)
		}
		return u.Query().Get("tok")
	}
	first, second := tokOf(), tokOf()
	if _, err := r.pair.Redeem(first, "A"); err == nil {
		t.Fatal("token antigo ainda vale")
	}
	if _, err := r.pair.Redeem(second, "B"); err != nil {
		t.Fatalf("token novo: %v", err)
	}
}

func TestChooseInterfaceChangesQRHost(t *testing.T) {
	r := newRig(t)
	if w := r.do(post("/api/interface", `{"ip":"8.8.8.8"}`)); w.Code != 400 {
		t.Fatalf("ip estranho: %d", w.Code)
	}
	if w := r.do(post("/api/interface", `{"ip":"100.64.0.2"}`)); w.Code != 200 {
		t.Fatalf("escolher: %d", w.Code)
	}
	if w := r.do(post("/api/qr", "{}")); !strings.Contains(w.Body.String(), `"host":"100.64.0.2"`) {
		t.Fatalf("%s", w.Body)
	}
}

func putAction(t *testing.T, r *rig, a actions.Action) {
	t.Helper()
	if err := r.reg.Put(a); err != nil {
		t.Fatal(err)
	}
}

func TestApprovalShowsRequestingDevice(t *testing.T) {
	r := newRig(t)
	id, _ := pairDevice(t, r, "Celular")
	putAction(t, r, actions.Action{ID: "a1", Kind: actions.KindExec, Item: "exec", Device: id,
		Params: map[string]string{"cmd": `["notepad.exe","a b"]`}})
	var d struct {
		Pending []approvalView
	}
	w := r.do(get("/api/approvals"))
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil || len(d.Pending) != 1 {
		t.Fatalf("%v %s", err, w.Body)
	}
	p := d.Pending[0]
	if p.DeviceName != "Celular" || p.Device != id || p.Description != `"notepad.exe" "a b"` {
		t.Fatalf("%+v", p)
	}
	if w := r.do(post("/api/approvals/a1/approve", `{}`)); w.Code != 200 {
		t.Fatalf("approve: %d", w.Code)
	}
	if w := r.do(post("/api/approvals/a1/approve", `{}`)); w.Code != 200 {
		t.Fatalf("idempotente: %d", w.Code)
	}
	if w := r.do(post("/api/approvals/zz/reject", `{}`)); w.Code != 404 {
		t.Fatalf("inexistente: %d", w.Code)
	}
}

func TestNoXSSFromDeviceName(t *testing.T) {
	r := newRig(t)
	evil := `<img src=x onerror=alert(1)>`
	id, _ := pairDevice(t, r, evil)
	putAction(t, r, actions.Action{ID: "a1", Kind: actions.KindApp, Item: "x", Device: id,
		Params: map[string]string{"k": evil}})
	// A API devolve JSON puro (escapado, sem HTML)...
	for _, p := range []string{"/api/approvals", "/api/devices"} {
		w := r.do(get(p))
		if ct := w.Header().Get("Content-Type"); ct != "application/json" || strings.Contains(w.Body.String(), "<img") {
			t.Fatalf("%s: %q %s", p, ct, w.Body)
		}
	}
	// ... e a página/JS servidos não têm sink de HTML nem o texto injetado.
	for _, p := range []string{"/", "/app.js"} {
		body := r.do(req{method: "GET", path: p}).Body.String()
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "onerror", "<img src=x"} {
			if strings.Contains(body, bad) {
				t.Fatalf("%s contém %q", p, bad)
			}
		}
	}
}

func TestSessionTokenFileIs0600(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "admin-token")
	if err := WriteSessionToken(p, secret); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(p)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", err, st)
	}
	if got, _ := ReadSessionToken(p); got != secret {
		t.Fatal(got)
	}
}

func TestAPKWithoutFileWarns(t *testing.T) {
	r := newRig(t)
	w := r.do(post("/api/apk", `{}`))
	if w.Code != 404 || !bytes.Contains(w.Body.Bytes(), []byte("scripts/build-apk.sh")) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
