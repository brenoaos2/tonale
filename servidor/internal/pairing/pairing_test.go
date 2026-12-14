package pairing

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/goleak"

	"painelpc/servidor/internal/clock"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

func newPairing(t *testing.T) (*Pairing, *clock.Fake, string) {
	t.Helper()
	dir := t.TempDir()
	clk := clock.NewFake(time.Unix(1000, 0))
	p, err := New(dir, clk)
	if err != nil {
		t.Fatal(err)
	}
	return p, clk, dir
}

func TestTokenSingleUse(t *testing.T) {
	p, _, _ := newPairing(t)
	tok := p.NewToken(time.Minute)
	if _, err := p.Redeem(tok, "celular"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Redeem(tok, "outro"); err != ErrBadToken {
		t.Fatalf("reuso: %v", err)
	}
}

func TestTokenExpires(t *testing.T) {
	p, clk, _ := newPairing(t)
	tok := p.NewToken(time.Minute)
	clk.Advance(time.Minute)
	if _, err := p.Redeem(tok, "x"); err != ErrTokenExpired {
		t.Fatalf("got %v", err)
	}
}

func TestNewTokenInvalidatesPrevious(t *testing.T) {
	p, _, _ := newPairing(t)
	old := p.NewToken(time.Minute)
	cur := p.NewToken(time.Minute)
	if _, err := p.Redeem(old, "x"); err != ErrBadToken {
		t.Fatalf("antigo: %v", err)
	}
	if _, err := p.Redeem(cur, "x"); err != nil {
		t.Fatalf("novo: %v", err)
	}
}

func TestTokenIs128BitsHex(t *testing.T) {
	p, _, _ := newPairing(t)
	if tok := p.NewToken(time.Minute); len(tok) != 32 {
		t.Fatalf("len=%d", len(tok))
	}
}

func TestRedeemAtomicConcurrent(t *testing.T) {
	p, _, _ := newPairing(t)
	tok := p.NewToken(time.Minute)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.Redeem(tok, "d"); err == nil {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatalf("sucessos=%d", ok.Load())
	}
}

func TestRevokedCredRejected(t *testing.T) {
	p, _, _ := newPairing(t)
	cred, _ := p.Redeem(p.NewToken(time.Minute), "cel")
	id, err := p.Authenticate(cred)
	if err != nil {
		t.Fatal(err)
	}
	var got string
	p.OnRevoke(func(d string) { got = d })
	_ = p.Revoke(id)
	if got != id {
		t.Fatalf("OnRevoke=%q", got)
	}
	if _, err := p.Authenticate(cred); err != ErrRevoked {
		t.Fatalf("got %v", err)
	}
	if _, err := p.Authenticate("lixo"); err != ErrBadCred {
		t.Fatalf("got %v", err)
	}
}

func TestCredPersistsAcrossRestartAsHashOnly(t *testing.T) {
	p, clk, dir := newPairing(t)
	cred, _ := p.Redeem(p.NewToken(time.Minute), "cel")
	raw, err := os.ReadFile(filepath.Join(dir, devicesFile))
	if err != nil {
		t.Fatal(err)
	}
	if contains(raw, cred) {
		t.Fatal("credencial em texto claro no disco")
	}
	h := sha256.Sum256([]byte(cred))
	if !contains(raw, hex.EncodeToString(h[:])) {
		t.Fatal("hash ausente")
	}
	p2, err := New(dir, clk)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p2.Authenticate(cred); err != nil {
		t.Fatal(err)
	}
	if len(p2.Devices()) != 1 || p2.Devices()[0].CredHash != "" {
		t.Fatal("Devices deve omitir o hash")
	}
}

func contains(b []byte, s string) bool { return strings.Contains(string(b), s) }

func TestCertReusedAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	c1, fp1, err := LoadOrCreateCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, fp2, err := LoadOrCreateCert(dir)
	if err != nil || fp1 != fp2 {
		t.Fatalf("fp mudou: %v %s %s", err, fp1, fp2)
	}
	sum := sha256.Sum256(c1.Certificate[0])
	if fp1 != hex.EncodeToString(sum[:]) || len(fp1) != 64 {
		t.Fatalf("fp inválida %s", fp1)
	}
}

func TestSensitiveFilesMode0600(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modo POSIX não se aplica; usa a pasta do perfil")
	}
	p, _, dir := newPairing(t)
	_, _, _ = LoadOrCreateCert(dir)
	_, _ = p.Redeem(p.NewToken(time.Minute), "x")
	for _, f := range []string{keyFile, certFile, devicesFile} {
		st, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v", f, st.Mode().Perm())
		}
	}
}

func TestQRPayloadFormat(t *testing.T) {
	s := QRPayload("192.168.0.10", 8443, "abc", "ff00")
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "painelpc" || u.Host != "pair" {
		t.Fatalf("%s %v", s, err)
	}
	q := u.Query()
	if q.Get("host") != "192.168.0.10" || q.Get("port") != "8443" || q.Get("tok") != "abc" || q.Get("fp") != "ff00" {
		t.Fatalf("%s", s)
	}
}

func TestRevokePersistsAcrossReload(t *testing.T) {
	p, clk, dir := newPairing(t)
	cred, _ := p.Redeem(p.NewToken(time.Minute), "cel")
	id, _ := p.Authenticate(cred)
	if err := p.Revoke(id); err != nil {
		t.Fatal(err)
	}
	p2, err := New(dir, clk)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p2.Authenticate(cred); err != ErrRevoked {
		t.Fatalf("got %v", err)
	}
	if !p2.IsRevoked(id) {
		t.Fatal("IsRevoked")
	}
}

func TestRevokeReportsSaveFailureButRevokesInMemory(t *testing.T) {
	p, _, dir := newPairing(t)
	cred, _ := p.Redeem(p.NewToken(time.Minute), "cel")
	id, _ := p.Authenticate(cred)
	p.path = filepath.Join(dir, "sumiu", devicesFile)
	called := false
	p.OnRevoke(func(string) { called = true })
	if err := p.Revoke(id); err == nil {
		t.Fatal("esperava erro de gravação")
	}
	if _, err := p.Authenticate(cred); err != ErrRevoked || !called {
		t.Fatalf("auth=%v called=%v", err, called)
	}
}

func TestHalfPresentCertRegeneratesWithWarning(t *testing.T) {
	dir := t.TempDir()
	_, fp1, _ := LoadOrCreateCert(dir)
	_ = os.Remove(filepath.Join(dir, keyFile))
	var buf strings.Builder
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	_, fp2, err := LoadOrCreateCert(dir)
	if err != nil || fp1 == fp2 || !strings.Contains(buf.String(), "regenerando") {
		t.Fatalf("err=%v same=%v log=%q", err, fp1 == fp2, buf.String())
	}
}
