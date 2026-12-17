// Package browserext liga o servidor à extensão do navegador, que acha a aba
// de um endereço e a traz para a frente. A extensão se conecta em
// 127.0.0.1 e prova quem é com o token gravado na pasta dela.
package browserext

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

//go:embed extension
var files embed.FS

const (
	// Path é a rota do WebSocket da extensão no servidor local.
	Path = "/ext"

	pingEvery    = 20 * time.Second // menos que os 30 s do service worker
	replyTimeout = 1500 * time.Millisecond
	helloTimeout = 5 * time.Second
	extDir       = "extensao"
	tokenFile    = "extension-token"
)

type request struct {
	ID  int64  `json:"id,omitempty"`
	URL string `json:"url,omitempty"`
}

type reply struct {
	ID    int64  `json:"id"`
	OK    bool   `json:"ok"`
	Title string `json:"title"`
	Token string `json:"token"`
}

type client struct {
	conn    *websocket.Conn
	replies chan reply
}

// Hub guarda as extensões conectadas (uma por navegador ou perfil).
type Hub struct {
	dir, token string

	mu      sync.Mutex
	clients []*client
	next    int64
}

// New lê (ou cria) o token em dir.
func New(dir string) (*Hub, error) {
	path := filepath.Join(dir, tokenFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		raw := make([]byte, 32)
		_, _ = rand.Read(raw)
		b = []byte(hex.EncodeToString(raw))
		err = os.WriteFile(path, b, 0o600)
	}
	if err != nil {
		return nil, err
	}
	return &Hub{dir: dir, token: strings.TrimSpace(string(b))}, nil
}

// Dir é a pasta a apontar em "Carregar sem compactação".
func (h *Hub) Dir() string { return filepath.Join(h.dir, extDir) }

// Installed diz se a pasta já foi gravada.
func (h *Hub) Installed() bool {
	_, err := os.Stat(filepath.Join(h.Dir(), "manifest.json"))
	return err == nil
}

// Connected é o número de extensões ligadas agora.
func (h *Hub) Connected() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Install grava a extensão e a configuração para o servidor local em port.
func (h *Hub) Install(port int) error {
	if err := os.MkdirAll(h.Dir(), 0o700); err != nil {
		return err
	}
	for _, name := range []string{"manifest.json", "background.js"} {
		b, err := files.ReadFile("extension/" + name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(h.Dir(), name), b, 0o600); err != nil {
			return err
		}
	}
	cfg, err := json.Marshal(map[string]string{"url": localURL(port), "token": h.token})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(h.Dir(), "config.json"), cfg, 0o600)
}

func localURL(port int) string {
	return "ws://127.0.0.1:" + strconv.Itoa(port) + Path
}

// ServeHTTP aceita a conexão de uma extensão. Páginas comuns são recusadas
// pela origem, e sem o token nada é aceito.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Origin"), "chrome-extension://") {
		http.Error(w, "origem não permitida", http.StatusForbidden)
		return
	}
	// A origem já foi conferida acima.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	if !h.hello(ctx, conn) {
		return
	}
	c := &client{conn: conn, replies: make(chan reply, 4)}
	h.add(c)
	defer h.remove(c)
	go ping(ctx, conn)
	c.read(ctx)
}

func read(ctx context.Context, conn *websocket.Conn) (reply, error) {
	var m reply
	_, b, err := conn.Read(ctx)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

func write(ctx context.Context, conn *websocket.Conn, m request) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, b)
}

func (h *Hub) hello(ctx context.Context, conn *websocket.Conn) bool {
	ctx, cancel := context.WithTimeout(ctx, helloTimeout)
	defer cancel()
	m, err := read(ctx, conn)
	return err == nil && subtle.ConstantTimeCompare([]byte(m.Token), []byte(h.token)) == 1
}

func ping(ctx context.Context, conn *websocket.Conn) {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if write(ctx, conn, request{}) != nil {
				return
			}
		}
	}
}

func (c *client) read(ctx context.Context) {
	for {
		m, err := read(ctx, c.conn)
		if err != nil {
			return
		}
		select {
		case c.replies <- m:
		default:
		}
	}
}

func (h *Hub) add(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients = append(h.clients, c)
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients = slices.DeleteFunc(h.clients, func(x *client) bool { return x == c })
}

func (h *Hub) snapshot() ([]*client, int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.next++
	return slices.Clone(h.clients), h.next
}

// FocusTab pede às extensões que foquem a aba do endereço; devolve o título
// dela. Falso se nenhuma tem a aba (ou nenhuma responde a tempo).
func (h *Hub) FocusTab(ctx context.Context, url string) (string, bool) {
	clients, id := h.snapshot()
	ctx, cancel := context.WithTimeout(ctx, replyTimeout)
	defer cancel()
	for _, c := range clients {
		if title, ok := c.ask(ctx, request{ID: id, URL: url}); ok {
			return title, true
		}
	}
	return "", false
}

func (c *client) ask(ctx context.Context, m request) (string, bool) {
	if write(ctx, c.conn, m) != nil {
		return "", false
	}
	for {
		select {
		case <-ctx.Done():
			return "", false
		case r := <-c.replies:
			if r.ID == m.ID {
				return r.Title, r.OK
			}
		}
	}
}
