// Package transport expõe o protocolo sobre WebSocket com TLS.
package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/metrics"
	"painelpc/servidor/internal/pairing"
	"painelpc/servidor/internal/protocol"
)

// Constantes de tempo e limite do transporte.
const (
	HelloTimeout     = 5 * time.Second  // prazo para o primeiro `hello`
	PingInterval     = 5 * time.Second  // período da checagem de inatividade
	PingTimeout      = 30 * time.Second // sem nenhuma mensagem por isso = sessão morta
	WriteTimeout     = 10 * time.Second
	ReadLimit        = 64 << 10 // 64 KiB por mensagem
	DefaultMaxUnauth = 16
	DefaultHz        = 1.0
	DefaultPageLimit = 50
	maxPageLimit     = 500
	sendQueue        = 64
)

// ActionService é o que o transporte precisa das ações (Tarefa 8/11).
type ActionService interface {
	Catalog(q string, offset, limit int) (items []protocol.CatalogItem, total int)
	Create(deviceID, item string, params map[string]string) (id string, pending bool, err error)
	Run(ctx context.Context, deviceID, id, arg string, force bool) protocol.RunRes
	States(deviceID string) map[string]protocol.State
	WatchStates(ctx context.Context, deviceID string) <-chan map[string]protocol.State
}

// IconProvider é opcional: o serviço que o implementa responde a `icon`.
type IconProvider interface {
	Icon(deviceID, id string) []byte
}

// Adopter é opcional: o serviço que o implementa herda as ações de
// pareamentos anteriores do mesmo aparelho.
type Adopter interface {
	Adopt(deviceID string, from []string)
}

// ApprovalNotifier é opcional: o serviço de ações que o implementa faz o
// transporte empurrar a decisão do admin ao aparelho dono.
type ApprovalNotifier interface {
	OnApprovalChange(f func(id string))
	Owner(id string) (string, bool)
	StateOf(id string) (protocol.State, bool)
}

// Sampler é o subconjunto de metrics.Sampler usado aqui.
type Sampler interface {
	Subscribe(id string, hz float64) <-chan metrics.Snapshot
	Unsubscribe(id string)
}

// Announcer publica o serviço na rede local (mDNS).
type Announcer interface {
	Announce(name string, port int) (stop func(), err error)
}

// Config configura o servidor.
type Config struct {
	Addr        string          // ex.: ":8443"
	Host        string          // nome mostrado no welcome e no mDNS
	Cert        tls.Certificate // do pairing.LoadOrCreateCert
	MaxUnauth   int             // 0 = DefaultMaxUnauth
	ExecAllowed func() bool     // nil = sempre falso
	APKPath     string          // APK oferecido ao app já pareado
}

// Deps são as dependências injetadas.
type Deps struct {
	Pairing   *pairing.Pairing
	Sampler   Sampler
	Actions   ActionService
	Clock     clock.Clock
	Announcer Announcer   // opcional
	Speed     SpeedTester // opcional
}

// Server aceita conexões WebSocket.
type Server struct {
	cfg  Config
	deps Deps

	ln        net.Listener
	nextID    atomic.Uint64
	unauth    atomic.Int64
	mu        sync.Mutex
	byDev     map[string]map[*session]struct{}
	wg        sync.WaitGroup
	base      context.Context
	closing   bool
	afterAuth atomic.Pointer[func()] // só testes: roda entre Authenticate e register
}

// NewServer cria o servidor e liga a revogação às sessões vivas.
func NewServer(cfg Config, deps Deps) *Server {
	if cfg.MaxUnauth <= 0 {
		cfg.MaxUnauth = DefaultMaxUnauth
	}
	s := &Server{cfg: cfg, deps: deps, byDev: map[string]map[*session]struct{}{}}
	deps.Pairing.OnRevoke(s.kickDevice)
	if n, ok := deps.Actions.(ApprovalNotifier); ok {
		n.OnApprovalChange(func(id string) { s.pushApproval(n, id) })
	}
	return s
}

func (s *Server) execAllowed() bool { return s.cfg.ExecAllowed != nil && s.cfg.ExecAllowed() }

// Listen abre o socket TLS e devolve o endereço real.
func (s *Server) Listen() (net.Addr, error) {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return nil, err
	}
	tc := &tls.Config{Certificates: []tls.Certificate{s.cfg.Cert}, MinVersion: tls.VersionTLS12}
	s.ln = tls.NewListener(ln, tc)
	return ln.Addr(), nil
}

// Run serve até ctx ser cancelado; depois fecha as sessões e o mDNS.
func (s *Server) Run(ctx context.Context) error {
	if s.ln == nil {
		if _, err := s.Listen(); err != nil {
			return err
		}
	}
	stopMDNS, err := s.announce()
	if err != nil {
		_ = s.ln.Close()
		return err
	}
	defer stopMDNS()
	var cancelBase context.CancelFunc
	s.base, cancelBase = context.WithCancel(context.Background())
	defer cancelBase()
	hs := &http.Server{Handler: http.HandlerFunc(s.handle), ReadHeaderTimeout: HelloTimeout}
	go func() {
		<-ctx.Done()
		_ = hs.Close() // fecha listener e conexões
	}()
	err = hs.Serve(s.ln)
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	cancelBase() // sessões sequestradas não são fechadas por hs.Close
	s.wg.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) announce() (func(), error) {
	if s.deps.Announcer == nil {
		return func() {}, nil
	}
	_, port, err := net.SplitHostPort(s.ln.Addr().String())
	if err != nil {
		return nil, err
	}
	return s.deps.Announcer.Announce(s.cfg.Host, atoiPort(port))
}

func atoiPort(p string) int {
	n := 0
	for _, c := range p {
		n = n*10 + int(c-'0')
	}
	return n
}

func (s *Server) register(sess *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.byDev[sess.deviceID]
	if m == nil {
		m = map[*session]struct{}{}
		s.byDev[sess.deviceID] = m
	}
	m[sess] = struct{}{}
}

func (s *Server) unregister(sess *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byDev[sess.deviceID], sess)
	if len(s.byDev[sess.deviceID]) == 0 {
		delete(s.byDev, sess.deviceID)
	}
}

// Connected diz se o aparelho tem alguma sessão aberta.
func (s *Server) Connected(deviceID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.byDev[deviceID]) > 0
}

// kickDevice (OnRevoke) manda err{revoked} e fecha as sessões vivas do aparelho.
func (s *Server) kickDevice(deviceID string) {
	s.mu.Lock()
	var live []*session
	for sess := range s.byDev[deviceID] {
		live = append(live, sess)
	}
	s.mu.Unlock()
	for _, sess := range live {
		sess.closeWith(protocol.Err{Code: protocol.CodeRevoked, Msg: "aparelho revogado"})
	}
}

// enter registra uma sessão em andamento; false se o servidor está encerrando.
func (s *Server) enter() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return false
	}
	s.wg.Add(1)
	return true
}
