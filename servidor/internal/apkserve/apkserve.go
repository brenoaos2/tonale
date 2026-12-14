// Package apkserve serve o APK do app pela LAN, sob demanda: um listener
// temporário, com caminho secreto, que fecha após 10 min ou no primeiro
// download concluído.
package apkserve

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"painelpc/servidor/internal/clock"
)

const (
	// DefaultTTL é por quanto tempo o download fica aberto.
	DefaultTTL = 10 * time.Minute
	// ContentType é o tipo MIME de um APK.
	ContentType = "application/vnd.android.package-archive"
	// FileName é o nome do arquivo servido.
	FileName = "painel-pc.apk"
	// DefaultPath é o APK relativo à raiz do repositório.
	DefaultPath = "app/build/app/outputs/flutter-apk/app-release.apk"

	shutdownWait = 5 * time.Second
	qrSize       = 320
)

// ErrNotFound indica que o APK configurado não existe.
var ErrNotFound = errors.New("APK não encontrado; rode scripts/build-apk.sh")

// Config configura o servidor de download.
type Config struct {
	Path  string        // vazio: PAINELPC_APK_PATH ou DefaultPath
	Port  int           // 0: porta aleatória
	TTL   time.Duration // 0: DefaultTTL
	Clock clock.Clock   // nil: relógio real
}

// Info descreve um download aberto.
type Info struct {
	URL       string
	ExpiresAt time.Time
	PNG       []byte // QR da URL
}

type session struct {
	srv   *http.Server
	token string
	path  string
	stop  chan struct{} // fechado por Close/substituição
	done  chan struct{} // fechado quando a sessão terminou por completo
	once  sync.Once
	dl    chan struct{} // sinal de download concluído
}

// Server abre e fecha o listener de download.
type Server struct {
	cfg Config
	mu  sync.Mutex
	cur *session
}

// New cria o servidor (nada escuta até Start).
func New(cfg Config) *Server {
	if cfg.Path == "" {
		cfg.Path = os.Getenv("PAINELPC_APK_PATH")
	}
	if cfg.Path == "" {
		cfg.Path = DefaultPath
	}
	if cfg.TTL <= 0 {
		cfg.TTL = DefaultTTL
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	return &Server{cfg: cfg}
}

// Path devolve o APK configurado.
func (s *Server) Path() string { return s.cfg.Path }

// Available diz se o APK existe.
func (s *Server) Available() bool { return isRegular(s.cfg.Path) }

func isRegular(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// Active diz se há um download aberto.
func (s *Server) Active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur != nil
}

// Start abre o download escutando em host (IP da LAN), substituindo um anterior.
func (s *Server) Start(host string) (Info, error) {
	if !s.Available() {
		return Info{}, ErrNotFound
	}
	tok, err := randToken()
	if err != nil {
		return Info{}, err
	}
	s.Close() // libera a porta (fixa) antes de abrir o novo listener
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(s.cfg.Port)))
	if err != nil {
		return Info{}, err
	}
	ses := &session{token: tok, path: s.cfg.Path, stop: make(chan struct{}), done: make(chan struct{}), dl: make(chan struct{}, 1)}
	ses.srv = &http.Server{Handler: ses, ReadHeaderTimeout: 10 * time.Second}
	s.mu.Lock()
	s.cur = ses
	s.mu.Unlock()
	go func() { _ = ses.srv.Serve(ln) }()
	go s.watch(ses)
	url := fmt.Sprintf("http://%s/d/%s/%s", net.JoinHostPort(host, strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)), tok, FileName)
	png, err := qrcode.Encode(url, qrcode.Medium, qrSize)
	if err != nil {
		s.Close()
		return Info{}, err
	}
	return Info{URL: url, ExpiresAt: s.cfg.Clock.Now().Add(s.cfg.TTL), PNG: png}, nil
}

// watch encerra a sessão por tempo, download concluído ou Close.
func (s *Server) watch(ses *session) {
	defer close(ses.done)
	select {
	case <-s.cfg.Clock.After(s.cfg.TTL):
	case <-ses.dl:
	case <-ses.stop:
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownWait)
	defer cancel()
	if ses.srv.Shutdown(ctx) != nil {
		_ = ses.srv.Close()
	}
	s.mu.Lock()
	if s.cur == ses {
		s.cur = nil
	}
	s.mu.Unlock()
}

// Close fecha o download aberto e espera o fim.
func (s *Server) Close() {
	s.mu.Lock()
	cur := s.cur
	s.mu.Unlock()
	if cur != nil {
		cur.close()
	}
}

func (x *session) close() {
	x.once.Do(func() { close(x.stop) })
	<-x.done
}

// ServeHTTP serve só GET /d/<token>/painel-pc.apk; todo o resto é 404.
func (x *session) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.Path != "/d/"+x.token+"/"+FileName {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(x.path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Header().Set("Content-Disposition", `attachment; filename="`+FileName+`"`)
	w.Header().Set("Cache-Control", "no-store")
	n, err := io.Copy(w, f)
	if err == nil && n == st.Size() {
		select {
		case x.dl <- struct{}{}:
		default:
		}
	}
}

func randToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
