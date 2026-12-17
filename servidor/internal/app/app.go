package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/admin"
	"painelpc/servidor/internal/apkserve"
	"painelpc/servidor/internal/browserext"
	"painelpc/servidor/internal/metrics"
	"painelpc/servidor/internal/pairing"
	"painelpc/servidor/internal/speedtest"
	"painelpc/servidor/internal/transport"
)

const (
	adminHost    = "127.0.0.1"
	shutdownWait = 5 * time.Second
)

// App é o servidor montado, com os sockets já abertos.
type App struct {
	opts    Options
	cols    []metrics.Collector
	pair    *pairing.Pairing
	svc     *actions.Service
	ext     *browserext.Hub
	tr      *transport.Server
	adm     *http.Server
	sampler *metrics.Sampler
	apk     *apkserve.Server
	admLn   net.Listener
	trAddr  net.Addr
	fp      string
	unlock  func()
	once    sync.Once
}

// New monta tudo e abre os sockets: lock de instância única, segredo de bootstrap,
// transporte TLS (todas as interfaces) e admin (só 127.0.0.1). Nada é servido até Run.
func New(opts Options) (*App, error) {
	if err := opts.fill(); err != nil {
		return nil, err
	}
	unlock, err := acquireLock(opts.DataDir) // antes de tocar o segredo de bootstrap
	if err != nil {
		return nil, err
	}
	a := &App{opts: opts, unlock: unlock}
	if err := a.assemble(); err != nil {
		a.release()
		return nil, err
	}
	return a, nil
}

func (a *App) assemble() error {
	o := a.opts
	secret, err := admin.NewSessionToken()
	if err != nil {
		return err
	}
	if err := admin.WriteSessionToken(SecretPath(o.DataDir), secret); err != nil {
		return err
	}
	cert, fp, err := pairing.LoadOrCreateCert(o.DataDir)
	if err != nil {
		return err
	}
	a.fp = fp
	if a.pair, err = pairing.New(o.DataDir, o.Clock); err != nil {
		return err
	}
	if a.ext, err = browserext.New(o.DataDir); err != nil {
		return err
	}
	if a.svc, err = buildActions(o, a.ext); err != nil {
		return err
	}
	a.cols = collectors(o)
	a.sampler = metrics.NewSampler(a.cols, o.Clock)
	if err := a.listenTransport(cert); err != nil {
		return err
	}
	return a.listenAdmin(secret)
}

func (a *App) listenTransport(cert tls.Certificate) error {
	o := a.opts
	var ann transport.Announcer = softAnnouncer{transport.ZeroconfAnnouncer{}}
	if o.Announcer != nil {
		ann = o.Announcer
	}
	a.tr = transport.NewServer(
		transport.Config{Addr: ":" + strconv.Itoa(o.Port), Host: o.Host, Cert: cert, ExecAllowed: a.svc.Approvals().AllowFree, APKPath: o.APKPath},
		transport.Deps{Pairing: a.pair, Sampler: a.sampler, Actions: a.svc, Clock: o.Clock, Announcer: ann, Speed: speedtest.New(speedtest.DefaultURL)},
	)
	addr, err := a.tr.Listen()
	if err != nil {
		return fmt.Errorf("porta %d do transporte: %w", o.Port, err)
	}
	a.trAddr = addr
	return nil
}

func (a *App) listenAdmin(secret string) error {
	o := a.opts
	ln, err := net.Listen("tcp", net.JoinHostPort(adminHost, strconv.Itoa(o.AdminPort)))
	if err != nil {
		return fmt.Errorf("porta %d do admin: %w", o.AdminPort, err)
	}
	a.admLn = ln
	a.apk = apkserve.New(apkserve.Config{Path: o.APKPath, Clock: o.Clock})
	h := admin.NewHandler(admin.Deps{
		Pairing: a.pair, Approvals: a.svc.Approvals(), APK: a.apk,
		Fingerprint: a.fp, Port: a.TransportPort(), BootstrapSecret: secret,
		Clock: o.Clock, Interfaces: interfacesWith(o.LANIP),
		Metrics: a.sampler, Deck: a.svc, Online: a.tr.Connected, Presets: a.svc.Presets(), Extension: a.ext,
	})
	// O painel no navegador fica aberto: ao encerrar, cancela os pedidos em voo.
	base, cancel := context.WithCancel(context.Background())
	a.adm = &http.Server{Handler: withExtension(a.ext, h), ReadHeaderTimeout: shutdownWait, BaseContext: func(net.Listener) context.Context { return base }}
	a.adm.RegisterOnShutdown(cancel)
	return nil
}

// withExtension serve o WebSocket da extensão fora das proteções da página de
// administração: ele tem as próprias (origem de extensão e token).
func withExtension(ext, admin http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == browserext.Path {
			ext.ServeHTTP(w, r)
			return
		}
		admin.ServeHTTP(w, r)
	})
}

// TransportPort é a porta TLS real.
func (a *App) TransportPort() int { return a.trAddr.(*net.TCPAddr).Port }

// AdminPort é a porta real do admin em 127.0.0.1.
func (a *App) AdminPort() int { return a.admLn.Addr().(*net.TCPAddr).Port }

// Pairing expõe o pareamento (testes e diagnóstico).
func (a *App) Pairing() *pairing.Pairing { return a.pair }

// Approvals expõe as aprovações pendentes (teste de integração).
func (a *App) Approvals() *actions.Approvals { return a.svc.Approvals() }

// Fingerprint é o SHA-256 do certificado do transporte.
func (a *App) Fingerprint() string { return a.fp }

// Run serve até ctx ser cancelado (ou um dos servidores falhar) e então encerra em
// ordem: transporte (sessões e mDNS), admin, download do APK e coletores (NVML).
// Libera o lock de instância no fim.
func (a *App) Run(parent context.Context) error {
	defer a.release()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	trDone, admDone := make(chan error, 1), make(chan error, 1)
	go func() { trDone <- a.tr.Run(ctx) }()
	go func() { admDone <- a.adm.Serve(a.admLn) }()
	log.Printf("painel-pc: transporte TLS na porta %d, admin em http://%s:%d", a.TransportPort(), adminHost, a.AdminPort())
	var first error
	trOpen, admOpen := true, true
	select {
	case first = <-trDone:
		trOpen = false
	case err := <-admDone:
		admOpen, first = false, unlessClosed(err)
	case <-ctx.Done():
	}
	cancel()
	sctx, stop := context.WithTimeout(context.Background(), shutdownWait)
	defer stop()
	if a.adm.Shutdown(sctx) != nil {
		_ = a.adm.Close() // handler preso: corta as conexões
	}
	if admOpen {
		<-admDone
	}
	if trOpen {
		<-trDone
	}
	a.apk.Close()
	a.releaseCollectors()
	return first
}

func unlessClosed(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (a *App) releaseCollectors() {
	for _, c := range a.cols {
		if r, ok := c.(metrics.Releaser); ok {
			r.Release()
		}
	}
}

func (a *App) release() { a.once.Do(a.unlock) }

// Close encerra um App que nunca chegou a rodar (fecha sockets e lock).
func (a *App) Close() {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = a.Run(ctx)
}
