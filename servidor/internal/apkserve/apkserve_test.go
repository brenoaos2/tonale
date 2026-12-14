package apkserve

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/goleak"

	"painelpc/servidor/internal/clock"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

func mkAPK(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "app.apk")
	if err := os.WriteFile(p, []byte("APKDATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "segredo.txt"), []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func get(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	c := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func waitInactive(t *testing.T, s *Server) {
	t.Helper()
	for i := 0; i < 200 && s.Active(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if s.Active() {
		t.Fatal("ainda ativo")
	}
}

func TestServesConfiguredAPKWithContentType(t *testing.T) {
	s := New(Config{Path: mkAPK(t)})
	defer s.Close()
	info, err := s.Start("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(info.PNG) == 0 {
		t.Fatal("sem QR")
	}
	resp, body := get(t, info.URL)
	if resp.StatusCode != 200 || body != "APKDATA" || resp.Header.Get("Content-Type") != ContentType {
		t.Fatalf("resp %d %q %q", resp.StatusCode, body, resp.Header.Get("Content-Type"))
	}
}

func TestNoTokenIs404(t *testing.T) {
	s := New(Config{Path: mkAPK(t)})
	defer s.Close()
	info, _ := s.Start("127.0.0.1")
	base := info.URL[:strings.Index(info.URL, "/d/")]
	for _, p := range []string{"/", "/painel-pc.apk", "/d/errado/painel-pc.apk", "/d//painel-pc.apk"} {
		if resp, _ := get(t, base+p); resp.StatusCode != 404 {
			t.Fatalf("%s: %d", p, resp.StatusCode)
		}
	}
}

func TestNoPathTraversalOrOtherFiles(t *testing.T) {
	s := New(Config{Path: mkAPK(t)})
	defer s.Close()
	info, _ := s.Start("127.0.0.1")
	prefix := info.URL[:strings.LastIndex(info.URL, "/")]
	for _, p := range []string{"/../segredo.txt", "/segredo.txt", "/%2e%2e/segredo.txt", "/../../etc/passwd"} {
		if resp, body := get(t, prefix+p); resp.StatusCode != 404 || strings.Contains(body, "nope") {
			t.Fatalf("%s: %d", p, resp.StatusCode)
		}
	}
}

func TestExpiresAfterTTL(t *testing.T) {
	clk := clock.NewFake(time.Unix(1000, 0))
	s := New(Config{Path: mkAPK(t), Clock: clk})
	info, err := s.Start("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance(DefaultTTL + time.Second)
	waitInactive(t, s)
	if _, err := http.Get(info.URL); err == nil { //nolint:bodyclose
		t.Fatal("listener ainda aberto")
	}
}

func TestClosesAfterDownload(t *testing.T) {
	s := New(Config{Path: mkAPK(t)})
	info, _ := s.Start("127.0.0.1")
	get(t, info.URL)
	waitInactive(t, s)
	if _, err := http.Get(info.URL); err == nil { //nolint:bodyclose
		t.Fatal("listener ainda aberto")
	}
}

func TestMissingAPK(t *testing.T) {
	s := New(Config{Path: filepath.Join(t.TempDir(), "nao-existe.apk")})
	if _, err := s.Start("127.0.0.1"); err != ErrNotFound {
		t.Fatalf("err = %v", err)
	}
	if s.Available() {
		t.Fatal("Available")
	}
}

func TestRestartReplacesToken(t *testing.T) {
	s := New(Config{Path: mkAPK(t)})
	defer s.Close()
	a, _ := s.Start("127.0.0.1")
	b, _ := s.Start("127.0.0.1")
	if a.URL == b.URL {
		t.Fatal("mesma URL")
	}
	if _, err := http.Get(a.URL); err == nil { //nolint:bodyclose
		t.Fatal("antigo ainda aberto")
	}
}

func TestRestartWithFixedPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	s := New(Config{Path: mkAPK(t), Port: port})
	defer s.Close()
	a, err := s.Start("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Start("127.0.0.1")
	if err != nil {
		t.Fatalf("segundo Start: %v", err)
	}
	if a.URL == b.URL {
		t.Fatal("mesma URL")
	}
	if resp, body := get(t, b.URL); resp.StatusCode != 200 || body != "APKDATA" {
		t.Fatal(resp.StatusCode)
	}
}
