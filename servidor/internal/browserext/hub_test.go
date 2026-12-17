package browserext

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func dial(t *testing.T, url, origin string) (*websocket.Conn, error) {
	t.Helper()
	c, _, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}})
	return c, err
}

// fakeExtension responde "achei" só para o endereço dado.
func fakeExtension(c *websocket.Conn, token, has string) {
	ctx := context.Background()
	_ = c.Write(ctx, websocket.MessageText, []byte(`{"token":"`+token+`"}`))
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var m request
		_ = json.Unmarshal(b, &m)
		out, _ := json.Marshal(reply{ID: m.ID, OK: m.URL == has, Title: "Aba"})
		_ = c.Write(ctx, websocket.MessageText, out)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("tempo esgotado")
}

func TestOnlyTheExtensionWithTokenFocuses(t *testing.T) {
	dir := t.TempDir()
	h, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http")

	if _, err := dial(t, url, "https://exemplo.com"); err == nil {
		t.Fatal("página comum não pode conectar")
	}
	bad, err := dial(t, url, "chrome-extension://abc")
	if err != nil {
		t.Fatal(err)
	}
	go fakeExtension(bad, "errado", "https://a.com")
	time.Sleep(50 * time.Millisecond)
	if h.Connected() != 0 {
		t.Fatal("token errado entrou")
	}

	good, err := dial(t, url, "chrome-extension://abc")
	if err != nil {
		t.Fatal(err)
	}
	defer good.CloseNow()
	go fakeExtension(good, h.token, "https://a.com")
	waitFor(t, func() bool { return h.Connected() == 1 })
	if title, ok := h.FocusTab(context.Background(), "https://a.com"); !ok || title != "Aba" {
		t.Fatal(title, ok)
	}
	if _, ok := h.FocusTab(context.Background(), "https://b.com"); ok {
		t.Fatal("não tem a aba")
	}
}

func TestInstallWritesTheFolderWithStableToken(t *testing.T) {
	dir := t.TempDir()
	h, err := New(dir)
	if err != nil || h.Installed() {
		t.Fatal(err)
	}
	if err := h.Install(47822); err != nil || !h.Installed() {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(filepath.Join(h.Dir(), "config.json"))
	if err != nil || !strings.Contains(string(cfg), "ws://127.0.0.1:47822/ext") || !strings.Contains(string(cfg), h.token) {
		t.Fatal(string(cfg), err)
	}
	if again, _ := New(dir); again.token != h.token {
		t.Fatal("o token mudou")
	}
}
