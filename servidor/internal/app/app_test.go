package app

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"go.uber.org/goleak"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/admin"
	"painelpc/servidor/internal/metrics"
	"painelpc/servidor/internal/protocol"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

// ---- fakes ----

type fakeCollector struct{ releases atomic.Int32 }

func (*fakeCollector) Name() string { return "fake" }
func (*fakeCollector) Collect(_ context.Context, s *metrics.Snapshot) error {
	s.CPU.Usage = 42
	s.RAM.UsedB, s.RAM.TotalB = 1, 2
	return nil
}
func (f *fakeCollector) Release() { f.releases.Add(1) }

type fakeAudio struct{ actions.AudioBackend }

func (fakeAudio) Available() bool { return false }

type fakeAnnouncer struct{ stopped chan struct{} }

func (f fakeAnnouncer) Announce(string, int) (func(), error) {
	return func() { close(f.stopped) }, nil
}

func fakePlatform() *Platform {
	return &Platform{
		GOOS:  "linux",
		Apps:  actions.NewAppCatalog(func() []actions.AppEntry { return nil }, time.Minute),
		Audio: fakeAudio{},
	}
}

func newTestApp(t *testing.T, dir string, col metrics.Collector) *App {
	t.Helper()
	a, err := New(Options{
		DataDir: dir, Platform: fakePlatform(), Collectors: []metrics.Collector{col},
		Announcer: fakeAnnouncer{stopped: make(chan struct{})}, Host: "pc-teste",
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func runApp(t *testing.T, a *App) (stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	return func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("shutdown não terminou")
			return nil
		}
	}
}

func dial(t *testing.T, a *App) *websocket.Conn {
	t.Helper()
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "wss://127.0.0.1:"+itoa(a.TransportPort()), &websocket.DialOptions{HTTPClient: hc})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow(); hc.CloseIdleConnections() })
	return c
}

func itoa(n int) string { return strconv.Itoa(n) }

func send(t *testing.T, c *websocket.Conn, raw string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
		t.Fatal(err)
	}
}

func recv(t *testing.T, c *websocket.Conn) any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	m, err := protocol.DecodeServer(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// ---- testes ----

func TestFullStackSmokePairSubscribeSnapshot(t *testing.T) {
	a := newTestApp(t, t.TempDir(), &fakeCollector{})
	stop := runApp(t, a)
	tok := a.Pairing().NewToken(time.Minute)
	c := dial(t, a)
	send(t, c, `{"t":"hello","v":3,"device":"celular","token":"`+tok+`"}`)
	w, ok := recv(t, c).(protocol.Welcome)
	if !ok || w.Cred == "" || w.Host != "pc-teste" || w.ExecAllowed {
		t.Fatalf("welcome: %+v", w)
	}
	send(t, c, `{"t":"sub","v":3,"topic":"metrics","hz":10}`)
	m, ok := recv(t, c).(protocol.Metrics)
	if !ok || m.CPU.Usage != 42 || m.RAM.TotalB != 2 {
		t.Fatalf("snapshot: %+v", m)
	}
	if !Status(a.AdminPort()) {
		t.Fatal("admin não responde")
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func TestShutdownReleasesEverythingAndStopsMDNS(t *testing.T) {
	col := &fakeCollector{}
	stopped := make(chan struct{})
	a, err := New(Options{DataDir: t.TempDir(), Platform: fakePlatform(), Collectors: []metrics.Collector{col}, Announcer: fakeAnnouncer{stopped: stopped}})
	if err != nil {
		t.Fatal(err)
	}
	stop := runApp(t, a)
	c := dial(t, a)
	tok := a.Pairing().NewToken(time.Minute)
	send(t, c, `{"t":"hello","v":3,"device":"x","token":"`+tok+`"}`)
	recv(t, c)
	send(t, c, `{"t":"sub","v":3,"topic":"metrics","hz":10}`)
	recv(t, c) // sessão viva com assinatura ativa durante o shutdown
	port := a.AdminPort()
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("mDNS não parou")
	}
	if col.releases.Load() == 0 {
		t.Fatal("coletor não liberado (NVML)")
	}
	if Status(port) {
		t.Fatal("admin ainda responde")
	}
}

func TestSecondInstanceFailsAndKeepsBootstrapSecret(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t, dir, &fakeCollector{})
	stop := runApp(t, a)
	before, err := os.ReadFile(SecretPath(dir))
	if err != nil || len(before) == 0 {
		t.Fatal(err)
	}
	_, err = New(Options{DataDir: dir, Platform: fakePlatform(), Collectors: []metrics.Collector{&fakeCollector{}}})
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("esperava ErrAlreadyRunning: %v", err)
	}
	after, _ := os.ReadFile(SecretPath(dir))
	if string(before) != string(after) {
		t.Fatal("segundo run sobrescreveu o segredo de bootstrap")
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	b := newTestApp(t, dir, &fakeCollector{}) // lock liberado após o shutdown
	b.Close()
}

func TestAdminListensOnLoopbackOnly(t *testing.T) {
	a := newTestApp(t, t.TempDir(), &fakeCollector{})
	defer a.Close()
	ip := a.admLn.Addr().(*net.TCPAddr).IP
	if !ip.IsLoopback() || ip.IsUnspecified() {
		t.Fatalf("admin em %v, esperava loopback", ip)
	}
}

func TestWelcomeExecAllowedFollowsFreeCommandSwitch(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t, dir, &fakeCollector{})
	stop := runApp(t, a)
	hello := func() protocol.Welcome {
		c := dial(t, a)
		send(t, c, `{"t":"hello","v":3,"device":"x","token":"`+a.Pairing().NewToken(time.Minute)+`"}`)
		w, _ := recv(t, c).(protocol.Welcome)
		return w
	}
	if hello().ExecAllowed {
		t.Fatal("execAllowed deveria ser false antes de ligar")
	}
	setFreeCommand(t, dir, a.AdminPort(), `{"enabled":true,"confirm":true}`)
	if !hello().ExecAllowed {
		t.Fatal("execAllowed deveria ser true depois de ligar pelo admin")
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// setFreeCommand faz o login do admin (código + cookie) e chama POST /api/free-command.
func setFreeCommand(t *testing.T, dir string, port int, body string) {
	t.Helper()
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	secret, _ := admin.ReadSessionToken(SecretPath(dir))
	code, err := admin.RequestLoginCode(base, secret)
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	post := func(path, b string) {
		req, _ := http.NewRequest(http.MethodPost, base+path, strings.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", base)
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
	}
	post("/login", `{"code":"`+code+`"}`)
	post("/api/free-command", body)
}

func TestEnvIntRejectsPortZeroAndOutOfRange(t *testing.T) {
	for _, v := range []string{"0", "70000", "-1"} {
		t.Setenv(EnvPort, v)
		if EnvInt(EnvPort, DefaultPort) != DefaultPort {
			t.Fatalf("aceitou %s", v)
		}
	}
}

func TestAllowFreeOffByDefaultAndSecretIs0600(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t, dir, &fakeCollector{})
	defer a.Close()
	if a.svc.Approvals().AllowFree() {
		t.Fatal("AllowFree deveria nascer desligado")
	}
	st, err := os.Stat(SecretPath(dir))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", err, st)
	}
}

func TestPortsFailClearlyWhenBusy(t *testing.T) {
	a := newTestApp(t, t.TempDir(), &fakeCollector{})
	defer a.Close()
	_, err := New(Options{DataDir: t.TempDir(), Port: a.TransportPort(), Platform: fakePlatform(), Collectors: []metrics.Collector{&fakeCollector{}}})
	if err == nil || !strings.Contains(err.Error(), "porta") {
		t.Fatalf("%v", err)
	}
}

func TestOpenPanelRequestsCodeAndLaunchesFixedArgv(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t, dir, &fakeCollector{})
	stop := runApp(t, a)
	var got []string
	base, err := OpenPanel(dir, a.AdminPort(), "linux", func(argv []string) error { got = argv; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "xdg-open" || !strings.HasPrefix(got[1], base+"/#c=") || len(got[1]) < len(base)+10 {
		t.Fatalf("%v", got)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserArgvWindows(t *testing.T) {
	got := BrowserArgv("windows", "http://127.0.0.1:1/#c=x")
	if len(got) != 3 || got[0] != "rundll32" || got[1] != "url.dll,FileProtocolHandler" {
		t.Fatal(got)
	}
}

func TestOpenPanelWithoutSecretExplains(t *testing.T) {
	_, err := OpenPanel(t.TempDir(), 1, "linux", func([]string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "painel-pc run") {
		t.Fatal(err)
	}
}

func TestSecretPathMatchesAdminDefault(t *testing.T) {
	t.Setenv(EnvDataDir, "")
	d, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := admin.SessionTokenFile()
	if SecretPath(d) != want {
		t.Fatalf("%s != %s", SecretPath(d), want)
	}
}

func TestEnvIntPorts(t *testing.T) {
	t.Setenv(EnvPort, "5000")
	if EnvInt(EnvPort, DefaultPort) != 5000 {
		t.Fatal("env")
	}
	t.Setenv(EnvPort, "abc")
	if EnvInt(EnvPort, DefaultPort) != DefaultPort {
		t.Fatal("padrão")
	}
	if DefaultPort != 47821 || DefaultAdminPort != 47822 {
		t.Fatal("portas padrão")
	}
}

func TestResolveAPKPathPrecedence(t *testing.T) {
	t.Setenv(EnvAPKPath, "/x/y.apk")
	if ResolveAPKPath() != "/x/y.apk" {
		t.Fatal("env")
	}
	t.Setenv(EnvAPKPath, "")
	root := t.TempDir()
	apk := filepath.Join(root, "app/build/app/outputs/flutter-apk/app-release.apk")
	if err := os.MkdirAll(filepath.Dir(apk), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(apk, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findUp(filepath.Join(root, "servidor", "dist"), "app/build/app/outputs/flutter-apk/app-release.apk", 6); got != apk {
		t.Fatalf("%q", got)
	}
}

func TestInterfacesOverrideComesFirst(t *testing.T) {
	l, err := interfacesWith("192.168.9.9")()
	if err != nil || len(l) == 0 || l[0].IP != "192.168.9.9" {
		t.Fatalf("%v %v", l, err)
	}
}
