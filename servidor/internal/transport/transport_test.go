package transport

import (
	"context"
	"crypto/tls"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"go.uber.org/goleak"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/metrics"
	"painelpc/servidor/internal/pairing"
	"painelpc/servidor/internal/protocol"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

// ---- stubs ----

type stubSampler struct {
	mu   sync.Mutex
	chs  map[string]chan metrics.Snapshot
	hzOf map[string]float64
}

func newStubSampler() *stubSampler {
	return &stubSampler{chs: map[string]chan metrics.Snapshot{}, hzOf: map[string]float64{}}
}

func (s *stubSampler) Subscribe(id string, hz float64) <-chan metrics.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.chs[id]
	if !ok {
		ch = make(chan metrics.Snapshot, 1)
		s.chs[id] = ch
	}
	s.hzOf[id] = hz
	return ch
}

func (s *stubSampler) Unsubscribe(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.chs, id)
	delete(s.hzOf, id)
}

func (s *stubSampler) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.chs)
}

func (s *stubSampler) hz(id string) (float64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.hzOf[id]
	return v, ok
}

// tick entrega um snapshot a todas as assinaturas (como o amostrador real).
func (s *stubSampler) tick(ts int64) {
	s.mu.Lock()
	chs := make([]chan metrics.Snapshot, 0, len(s.chs))
	for _, c := range s.chs {
		chs = append(chs, c)
	}
	s.mu.Unlock()
	for _, c := range chs {
		c <- metrics.Snapshot{T: protocol.TopicMetrics, TS: ts}
	}
}

type stubActions struct{}

func (stubActions) Catalog(q string, offset, limit int) ([]protocol.CatalogItem, int) {
	return nil, 0
}
func (stubActions) Create(string, string, map[string]string) (string, bool, error) {
	return "id1", false, nil
}
func (stubActions) Run(context.Context, string, string, string, bool) protocol.RunRes {
	return protocol.RunRes{OK: true}
}
func (stubActions) States(string) map[string]protocol.State { return nil }
func (stubActions) WatchStates(ctx context.Context, _ string) <-chan map[string]protocol.State {
	return make(chan map[string]protocol.State)
}

// ---- harness ----

type env struct {
	t       *testing.T
	clk     *clock.Fake
	pair    *pairing.Pairing
	sampler *stubSampler
	url     string
	srv     *Server
}

func newEnv(t *testing.T, mutate func(*Config)) *env {
	t.Helper()
	return newEnvActions(t, mutate, stubActions{})
}

func newEnvActions(t *testing.T, mutate func(*Config), acts ActionService) *env {
	t.Helper()
	dir := t.TempDir()
	clk := clock.NewFake(time.Unix(1_000_000, 0))
	cert, _, err := pairing.LoadOrCreateCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := pairing.New(dir, clk)
	if err != nil {
		t.Fatal(err)
	}
	sm := newStubSampler()
	cfg := Config{Addr: "127.0.0.1:0", Host: "pc-teste", Cert: cert, ExecAllowed: func() bool { return true }}
	if mutate != nil {
		mutate(&cfg)
	}
	srv := NewServer(cfg, Deps{Pairing: p, Sampler: sm, Actions: acts, Clock: clk})
	addr, err := srv.Listen()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return &env{t: t, clk: clk, pair: p, sampler: sm, srv: srv, url: "wss://" + addr.String()}
}

func (e *env) dial() *websocket.Conn {
	e.t.Helper()
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	t := e.t
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, e.url, &websocket.DialOptions{HTTPClient: hc})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow(); hc.CloseIdleConnections() })
	return c
}

func send(t *testing.T, c *websocket.Conn, raw string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
		t.Fatal(err)
	}
}

func recvErr(c *websocket.Conn, d time.Duration) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		return nil, err
	}
	return protocol.DecodeServer(b)
}

func recv(t *testing.T, c *websocket.Conn) any {
	t.Helper()
	m, err := recvErr(c, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// expectClosed lê até a conexão fechar.
func expectClosed(t *testing.T, c *websocket.Conn) {
	t.Helper()
	for i := 0; i < 5; i++ {
		if _, err := recvErr(c, 3*time.Second); err != nil {
			if strings.Contains(err.Error(), "deadline") {
				t.Fatal("conexão não fechou")
			}
			return
		}
	}
	t.Fatal("conexão não fechou")
}

func (e *env) pairNew(name string) (*websocket.Conn, string) {
	e.t.Helper()
	tok := e.pair.NewToken(time.Minute)
	c := e.dial()
	send(e.t, c, `{"t":"hello","v":3,"device":"`+name+`","token":"`+tok+`"}`)
	w, ok := recv(e.t, c).(protocol.Welcome)
	if !ok || w.Cred == "" {
		e.t.Fatalf("welcome sem cred: %+v", w)
	}
	return c, w.Cred
}

func (e *env) loginCred(cred string) *websocket.Conn {
	e.t.Helper()
	c := e.dial()
	send(e.t, c, `{"t":"hello","v":3,"device":"x","cred":"`+cred+`"}`)
	if _, ok := recv(e.t, c).(protocol.Welcome); !ok {
		e.t.Fatal("sem welcome")
	}
	return c
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout esperando: %s", what)
}

// ---- testes ----

func TestHelloWithValidTokenReturnsCred(t *testing.T) {
	e := newEnv(t, nil)
	c, cred := e.pairNew("meu-celular")
	_ = c
	if len(cred) == 0 {
		t.Fatal("sem cred")
	}
	c2 := e.dial()
	send(t, c2, `{"t":"hello","v":3,"device":"meu-celular","cred":"`+cred+`"}`)
	w := recv(t, c2).(protocol.Welcome)
	if w.Cred != "" || w.Host != "pc-teste" || !w.ExecAllowed {
		t.Fatalf("welcome: %+v", w)
	}
}

func TestWelcomeExecAllowedFalse(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.ExecAllowed = func() bool { return false } })
	tok := e.pair.NewToken(time.Minute)
	c := e.dial()
	send(t, c, `{"t":"hello","v":3,"device":"a","token":"`+tok+`"}`)
	if w := recv(t, c).(protocol.Welcome); w.ExecAllowed {
		t.Fatal("execAllowed deveria ser falso")
	}
}

func TestHelloWithBadTokenErrAuth(t *testing.T) {
	e := newEnv(t, nil)
	c := e.dial()
	send(t, c, `{"t":"hello","v":3,"device":"a","token":"errado"}`)
	if m, ok := recv(t, c).(protocol.Err); !ok || m.Code != protocol.CodeAuth {
		t.Fatalf("got %+v", m)
	}
	expectClosed(t, c)
}

func TestVersionMismatchErrVersion(t *testing.T) {
	e := newEnv(t, nil)
	c := e.dial()
	send(t, c, `{"t":"hello","v":99,"device":"a","token":"x","extra":1}`)
	if m, ok := recv(t, c).(protocol.Err); !ok || m.Code != protocol.CodeVersion {
		t.Fatalf("got %+v", m)
	}
	expectClosed(t, c)
}

func TestVersionMismatchAfterAuthErrVersion(t *testing.T) {
	e := newEnv(t, nil)
	c, _ := e.pairNew("a")
	send(t, c, `{"t":"ping","v":9}`)
	if m, ok := recv(t, c).(protocol.Err); !ok || m.Code != protocol.CodeVersion {
		t.Fatalf("got %+v", m)
	}
	expectClosed(t, c)
}

func TestNonHelloFirstClosesConn(t *testing.T) {
	e := newEnv(t, nil)
	c := e.dial()
	send(t, c, `{"t":"sub","v":3,"topic":"metrics"}`)
	expectClosed(t, c)
	if e.sampler.count() != 0 {
		t.Fatal("não deveria assinar sem autenticar")
	}
}

func TestHelloTimeoutClosesConn(t *testing.T) {
	e := newEnv(t, nil)
	c := e.dial()
	time.Sleep(50 * time.Millisecond) // deixa o servidor armar o prazo
	e.clk.Advance(HelloTimeout)
	expectClosed(t, c)
}

func TestRevokedCredErrRevokedAndClosed(t *testing.T) {
	e := newEnv(t, nil)
	_, cred := e.pairNew("a")
	id, _ := e.pair.Authenticate(cred)
	_ = e.pair.Revoke(id)
	c := e.dial()
	send(t, c, `{"t":"hello","v":3,"device":"a","cred":"`+cred+`"}`)
	if m, ok := recv(t, c).(protocol.Err); !ok || m.Code != protocol.CodeRevoked {
		t.Fatalf("got %+v", m)
	}
	expectClosed(t, c)
}

func TestRevokeClosesLiveSession(t *testing.T) {
	e := newEnv(t, nil)
	c, cred := e.pairNew("a")
	send(t, c, `{"t":"sub","v":3,"topic":"metrics","hz":1}`)
	waitFor(t, "assinatura", func() bool { return e.sampler.count() == 1 })
	id, _ := e.pair.Authenticate(cred)
	_ = e.pair.Revoke(id)
	if m, ok := recv(t, c).(protocol.Err); !ok || m.Code != protocol.CodeRevoked {
		t.Fatalf("got %+v", m)
	}
	expectClosed(t, c)
	waitFor(t, "assinaturas canceladas", func() bool { return e.sampler.count() == 0 })
}

func TestSubMetricsStreamsAtRequestedRate(t *testing.T) {
	e := newEnv(t, nil)
	c, _ := e.pairNew("a")
	send(t, c, `{"t":"sub","v":3,"topic":"metrics","hz":2}`)
	waitFor(t, "assinatura", func() bool { return e.sampler.count() == 1 })
	if hz, _ := e.sampler.hz(firstID(e.sampler)); hz != 2 {
		t.Fatalf("hz=%v", hz)
	}
	e.sampler.tick(1000)
	if m, ok := recv(t, c).(protocol.Metrics); !ok || m.TS != 1000 {
		t.Fatalf("got %+v", m)
	}
}

func firstID(s *stubSampler) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.chs {
		return id
	}
	return ""
}

func TestUnsubStopsSampling(t *testing.T) {
	e := newEnv(t, nil)
	c, _ := e.pairNew("a")
	send(t, c, `{"t":"sub","v":3,"topic":"metrics"}`)
	waitFor(t, "assinatura", func() bool { return e.sampler.count() == 1 })
	send(t, c, `{"t":"unsub","v":3,"topic":"metrics"}`)
	waitFor(t, "desassinou", func() bool { return e.sampler.count() == 0 })
}

func TestPingTimeoutDropsSessionAndUnsubscribes(t *testing.T) {
	e := newEnv(t, nil)
	c, _ := e.pairNew("a")
	send(t, c, `{"t":"sub","v":3,"topic":"metrics"}`)
	waitFor(t, "assinatura", func() bool { return e.sampler.count() == 1 })
	time.Sleep(50 * time.Millisecond) // vigia armado
	e.clk.Advance(PingTimeout + PingInterval)
	waitFor(t, "sessão derrubada", func() bool { return e.sampler.count() == 0 })
	expectClosed(t, c)
}

func TestPingKeepsSessionAlive(t *testing.T) {
	e := newEnv(t, nil)
	c, _ := e.pairNew("a")
	send(t, c, `{"t":"sub","v":3,"topic":"metrics"}`)
	waitFor(t, "assinatura", func() bool { return e.sampler.count() == 1 })
	time.Sleep(50 * time.Millisecond)
	for i := 0; i < 8; i++ {
		e.clk.Advance(PingInterval)
		send(t, c, `{"t":"ping","v":3}`)
		if _, ok := recv(t, c).(protocol.Pong); !ok {
			t.Fatal("esperava pong")
		}
	}
	if e.sampler.count() != 1 {
		t.Fatal("sessão ativa foi derrubada")
	}
}

func TestTwoDevicesIndependentRates(t *testing.T) {
	e := newEnv(t, nil)
	a, _ := e.pairNew("lento")
	b, _ := e.pairNew("rapido")
	send(t, a, `{"t":"sub","v":3,"topic":"metrics","hz":1}`)
	send(t, b, `{"t":"sub","v":3,"topic":"metrics","hz":5}`)
	waitFor(t, "duas assinaturas", func() bool { return e.sampler.count() == 2 })
	const ticks = 11
	for i := 0; i < ticks; i++ { // amostrador na maior taxa: 5 Hz = 200 ms
		e.sampler.tick(int64(i) * 200)
	}
	e.sampler.tick(ticks * 200) // garante que os anteriores foram consumidos
	na, nb := drain(a), drain(b)
	if nb < ticks || na < 2 || na > 4 {
		t.Fatalf("lento=%d rapido=%d", na, nb)
	}
}

func drain(c *websocket.Conn) int {
	n := 0
	for {
		if _, err := recvErr(c, 300*time.Millisecond); err != nil {
			return n
		}
		n++
	}
}

func TestUnauthConnectionCap(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.MaxUnauth = 2 })
	e.dial()
	e.dial()
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	defer hc.CloseIdleConnections()
	_, resp, err := websocket.Dial(context.Background(), e.url, &websocket.DialOptions{HTTPClient: hc})
	if err == nil || resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, got %v %v", resp, err)
	}
}

func TestOversizedMessageClosesConn(t *testing.T) {
	e := newEnv(t, nil)
	c, _ := e.pairNew("a")
	send(t, c, `{"t":"ping","v":3,"pad":"`+strings.Repeat("x", ReadLimit)+`"}`)
	expectClosed(t, c)
}

type stubAnnouncer struct {
	mu      sync.Mutex
	name    string
	port    int
	stopped bool
}

func (a *stubAnnouncer) Announce(name string, port int) (func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.name, a.port = name, port
	return func() { a.mu.Lock(); a.stopped = true; a.mu.Unlock() }, nil
}

func TestRunAnnouncesAndStopsMDNS(t *testing.T) {
	dir := t.TempDir()
	clk := clock.NewFake(time.Unix(1, 0))
	cert, _, _ := pairing.LoadOrCreateCert(dir)
	p, _ := pairing.New(dir, clk)
	an := &stubAnnouncer{}
	srv := NewServer(Config{Addr: "127.0.0.1:0", Host: "pc", Cert: cert},
		Deps{Pairing: p, Sampler: newStubSampler(), Actions: stubActions{}, Clock: clk, Announcer: an})
	addr, err := srv.Listen()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	waitFor(t, "anúncio", func() bool { an.mu.Lock(); defer an.mu.Unlock(); return an.port != 0 })
	if an.name != "pc" || addr.String() == "" {
		t.Fatalf("anúncio: %+v", an)
	}
	cancel()
	<-done
	if !an.stopped {
		t.Fatal("mDNS não foi parado")
	}
}

func TestRevokeBetweenAuthAndRegisterClosesSession(t *testing.T) {
	e := newEnv(t, nil)
	_, cred := e.pairNew("a")
	id, _ := e.pair.Authenticate(cred)
	hook := func() { _ = e.pair.Revoke(id) } // janela do handshake
	e.srv.afterAuth.Store(&hook)
	c := e.dial()
	send(t, c, `{"t":"hello","v":3,"device":"a","cred":"`+cred+`"}`)
	// Authenticate já passou quando o hook revoga; esperamos err{revoked}.
	if m, ok := recv(t, c).(protocol.Err); !ok || m.Code != protocol.CodeRevoked {
		t.Fatalf("got %+v", m)
	}
	expectClosed(t, c)
}
