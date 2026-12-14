package protocol

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const fixturesDir = "../../../protocolo/fixtures"

func f64(v float64) *float64 { return &v }

var clientWant = map[string]any{
	"hello_pair":  Hello{T: "hello", V: 3, Device: "Celular", Token: "0123456789abcdef0123456789abcdef"},
	"hello_cred":  Hello{T: "hello", V: 3, Device: "Celular", Cred: "c3JlZGVuY2lhbC1kZS1leGVtcGxv"},
	"sub":         Sub{T: "sub", V: 3, Topic: "metrics", Hz: f64(2)},
	"unsub":       Unsub{T: "unsub", V: 3, Topic: "metrics"},
	"catalog_req": CatalogReq{T: "catalog", V: 3, Q: "navegador", Limit: 50},
	"create":      Create{T: "create", V: 3, Item: "url", Params: map[string]string{"url": "https://example.com"}},
	"run":         Run{T: "run", V: 3, ID: "app:firefox"},
	"ping":        Ping{T: "ping", V: 3},
	"icon_req":    IconReq{T: "icon", V: 3, ID: "a1"},
	"run_close":   Run{T: "run", V: 3, ID: "app:firefox", Arg: "close"},
	"run_force":   Run{T: "run", V: 3, ID: "app:firefox", Arg: "--private", Force: true},
}

var serverWant = map[string]any{
	"icon":         Icon{T: "icon", ID: "a1", PNG: []byte("png")},
	"welcome_pair": Welcome{T: "welcome", V: 3, Host: "DESKTOP-PC", Cred: "c3JlZGVuY2lhbC1kZS1leGVtcGxv"},
	"welcome_cred": Welcome{T: "welcome", V: 3, Host: "DESKTOP-PC", ExecAllowed: true},
	"metrics_full": Metrics{T: "metrics", TS: 1765600000000,
		CPU:  CPU{Usage: 37.5, PerCore: []float64{40, 35, 38, 37}, TempC: f64(61.5)},
		RAM:  RAM{UsedB: 8589934592, TotalB: 17179869184},
		GPU:  &GPU{Usage: 22, VRAMUsedB: 2147483648, VRAMTotalB: 8589934592, TempC: 55},
		Disk: Disk{ReadBps: 1048576, WriteBps: 524288},
		Top:  []ProcUse{{Name: "chrome", Count: 23, CPU: 12.5, Mem: 1073741824}},
		WSL: &WSL{State: "running", MemUsed: 8589934592, MemTotal: 16106127360, SwapUsed: 1048576, SwapTotal: 4294967296,
			DiskFree: 942000000000, UptimeS: 3600, Top: []ProcUse{{Name: "node", Count: 8, Mem: 1610612736}}},
		Power: &Power{AC: true, Battery: intPtr(87), Watts: floatPtr(-12.5)},
		Net:   Net{RxBps: 125000, TxBps: 62500}},
	"metrics_no_gpu": Metrics{T: "metrics", TS: 1765600001000,
		CPU: CPU{Usage: 12, PerCore: []float64{12, 12}},
		RAM: RAM{UsedB: 4294967296, TotalB: 17179869184}},
	"catalog": Catalog{T: "catalog", Total: 2, Items: []CatalogItem{
		{Item: "app:firefox", Label: "Firefox", Kind: "app", Icon: "firefox", Available: true},
		{Item: "media:playpause", Label: "Play/Pausa", Kind: "media", Icon: "play", Available: true}}},
	"created":  Created{T: "created", ID: "btn-1"},
	"pending":  Pending{T: "pending", ID: "btn-1"},
	"approved": Approved{T: "approved", ID: "btn-1"},
	"rejected": Rejected{T: "rejected", ID: "btn-1"},
	"states_full": States{T: "states", Full: true, Map: map[string]State{
		"btn-1": {Active: true, Value: f64(50), Approval: ApprovalOK},
		"btn-2": {Approval: ApprovalPending},
		"btn-3": {Approval: ApprovalOK, Unavailable: true}}},
	"states_delta": States{T: "states", Map: map[string]State{"btn-2": {Approval: ApprovalRejected}}},
	"runres_ok":    RunRes{T: "runres", ID: "btn-1", OK: true},
	"pong":         Pong{T: "pong"},
}

func init() {
	for _, c := range []string{"version", "auth", "revoked", "unavailable", "denied", "pending"} {
		serverWant["err_"+c] = Err{T: "err", Code: c, Msg: "erro " + c}
	}
	for _, c := range []string{"denied", "pending", "unavailable", "failed"} {
		serverWant["runres_"+c] = RunRes{T: "runres", ID: "btn-1", Code: c, Msg: "falha " + c}
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixturesDir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func normalize(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEveryFixtureIsCovered(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(fixturesDir, "*.json"))
	if len(files) == 0 {
		t.Fatal("nenhuma fixture encontrada")
	}
	seen := map[string]bool{"hello_v1": true}
	for _, f := range files {
		n := strings.TrimSuffix(filepath.Base(f), ".json")
		_, c := clientWant[n]
		_, s := serverWant[n]
		if !c && !s && n != "hello_v1" {
			t.Errorf("fixture sem expectativa: %s", n)
		}
		seen[n] = true
	}
	for _, m := range []map[string]any{clientWant, serverWant} {
		for n := range m {
			if !seen[n] {
				t.Errorf("expectativa sem fixture: %s", n)
			}
		}
	}
}

func TestClientFixturesDecodeToExpectedValues(t *testing.T) {
	for name, want := range clientWant {
		got, err := Decode(readFixture(t, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: obtido %#v, esperado %#v", name, got, want)
		}
	}
}

func TestServerFixturesRoundTrip(t *testing.T) {
	for name, want := range serverWant {
		raw := readFixture(t, name)
		got, err := DecodeServer(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: obtido %#v, esperado %#v", name, got, want)
		}
		out, err := Encode(want)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(normalize(t, out), normalize(t, raw)) {
			t.Errorf("%s: encode %s difere da fixture %s", name, out, raw)
		}
	}
}

func TestDecodeUnknownType(t *testing.T) {
	_, err := Decode([]byte(`{"t":"nope","v":3}`))
	if !errors.Is(err, ErrUnknownType) {
		t.Fatalf("esperava ErrUnknownType, obtido %v", err)
	}
}

func TestDecodeVersionMismatch(t *testing.T) {
	if _, err := Decode(readFixture(t, "hello_v1")); !errors.Is(err, ErrVersion) {
		t.Fatalf("hello v:2: esperava ErrVersion, obtido %v", err)
	}
	for _, in := range []string{
		`{"t":"ping","v":1}`, `{"t":"ping"}`, `{"t":"run","v":0,"id":"x"}`,
		`{"t":"sub","v":9,"topic":"deck"}`,
	} {
		if _, err := Decode([]byte(in)); !errors.Is(err, ErrVersion) {
			t.Errorf("%s: esperava ErrVersion, obtido %v", in, err)
		}
	}
}

func TestDecodeRejectsUnknownFieldsAndGarbage(t *testing.T) {
	for _, in := range []string{`{"t":"ping","v":3,"extra":1}`, `not json`, `{}`, `[]`, ``} {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("%q: esperava erro", in)
		}
	}
}

func TestEncodeRejectsClientMessage(t *testing.T) {
	if _, err := Encode(Ping{}); err == nil {
		t.Fatal("esperava erro ao codificar mensagem de cliente")
	}
}

func TestEncodeSetsTypeAndKeepsNullTemp(t *testing.T) {
	out, err := Encode(Metrics{})
	if err != nil {
		t.Fatal(err)
	}
	m := normalize(t, out).(map[string]any)
	if m["t"] != "metrics" {
		t.Fatalf("t = %v", m["t"])
	}
	cpu := m["cpu"].(map[string]any)
	if v, ok := cpu["tempC"]; !ok || v != nil {
		t.Fatalf("tempC deve ser null explícito, obtido %v", cpu["tempC"])
	}
	if _, ok := m["gpu"]; ok {
		t.Fatal("gpu deve ser omitido quando nil")
	}
}

func TestDecodeVersionMismatchWithUnknownField(t *testing.T) {
	_, err := Decode([]byte(`{"t":"hello","v":99,"novo":1}`))
	if !errors.Is(err, ErrVersion) {
		t.Fatalf("esperava ErrVersion, obtido %v", err)
	}
}

func TestEncodeNeverEmitsNullCollections(t *testing.T) {
	cases := map[string][]string{"metrics": {"cpu.perCore"}, "catalog": {"items"}, "states": {"map"}}
	for typ, paths := range cases {
		var msg any
		switch typ {
		case "metrics":
			msg = Metrics{}
		case "catalog":
			msg = Catalog{}
		default:
			msg = States{}
		}
		out, err := Encode(msg)
		if err != nil {
			t.Fatal(err)
		}
		m := normalize(t, out).(map[string]any)
		for _, p := range paths {
			var v any = m
			for _, k := range strings.Split(p, ".") {
				v = v.(map[string]any)[k]
			}
			if v == nil {
				t.Errorf("%s: %s saiu null", typ, p)
			}
		}
	}
}

func intPtr(v int) *int { return &v }

func floatPtr(v float64) *float64 { return &v }
