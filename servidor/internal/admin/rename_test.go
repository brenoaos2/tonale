package admin

import (
	"strings"
	"testing"
)

func TestRenameDeviceRoute(t *testing.T) {
	r := newRig(t)
	id, _ := pairDevice(t, r, "Celular")
	q := req{method: "POST", path: "/api/devices/" + id + "/name", body: `{"name":"Da mesa"}`,
		cookie: true, origin: "http://127.0.0.1:7777", ctype: "application/json"}
	if w := r.do(q); w.Code != 200 {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	if body := r.do(get("/api/devices")).Body.String(); !strings.Contains(body, `"alias":"Da mesa"`) {
		t.Fatalf("lista = %s", body)
	}
	anon := q
	anon.cookie = false
	if w := r.do(anon); w.Code == 200 {
		t.Fatal("sem sessão deveria recusar")
	}
	q.path = "/api/devices/nada/name"
	if w := r.do(q); w.Code != 404 {
		t.Fatalf("desconhecido: %d", w.Code)
	}
}
