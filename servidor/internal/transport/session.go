package transport

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"painelpc/servidor/internal/pairing"
	"painelpc/servidor/internal/protocol"
)

type outMsg struct {
	data  []byte
	final bool // grava e fecha a conexão
}

type session struct {
	srv       *Server
	conn      *websocket.Conn
	id        string
	deviceID  string
	ctx       context.Context
	cancel    context.CancelFunc
	out       chan outMsg
	lastRecv  atomic.Int64 // UnixNano pelo Clock
	subs      map[string]context.CancelFunc
	wg        sync.WaitGroup
	hasUnauth bool
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if s.serveApp(w, r) {
		return
	}
	if s.unauth.Add(1) > int64(s.cfg.MaxUnauth) {
		s.unauth.Add(-1)
		http.Error(w, "muitas conexões", http.StatusServiceUnavailable)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.unauth.Add(-1)
		return
	}
	if !s.enter() {
		s.unauth.Add(-1)
		_ = conn.CloseNow()
		return
	}
	defer s.wg.Done()
	conn.SetReadLimit(ReadLimit)
	sess := &session{srv: s, conn: conn, hasUnauth: true, subs: map[string]context.CancelFunc{}}
	sess.ctx, sess.cancel = context.WithCancel(s.base)
	defer sess.finish()
	if !sess.handshake() {
		return
	}
	sess.run()
}

// releaseUnauth devolve a vaga de conexão não autenticada, uma única vez.
func (c *session) releaseUnauth() {
	if c.hasUnauth {
		c.hasUnauth = false
		c.srv.unauth.Add(-1)
	}
}

func (c *session) finish() {
	c.releaseUnauth()
	c.cancel()
	c.stopAllSubs()
	c.wg.Wait()
	if c.deviceID != "" {
		c.srv.unregister(c)
	}
	_ = c.conn.CloseNow()
}

// readMsg lê e decodifica uma mensagem; d > 0 impõe prazo pelo Clock.
func (c *session) readMsg(d time.Duration) (any, error) {
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	if d > 0 {
		timer := c.srv.deps.Clock.After(d)
		go func() {
			select {
			case <-timer:
				cancel()
			case <-ctx.Done():
			}
		}()
	}
	_, data, err := c.conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	return protocol.Decode(data)
}

func (c *session) writeDirect(msg any) error {
	data, err := protocol.Encode(msg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.ctx, WriteTimeout)
	defer cancel()
	return c.conn.Write(ctx, websocket.MessageText, data)
}

func (c *session) reject(code, msg string) {
	_ = c.writeDirect(protocol.Err{Code: code, Msg: msg})
	_ = c.conn.Close(websocket.StatusPolicyViolation, code)
}

// handshake espera o hello (5 s), autentica e envia o welcome.
func (c *session) handshake() bool {
	msg, err := c.readMsg(HelloTimeout)
	if errors.Is(err, protocol.ErrVersion) {
		c.reject(protocol.CodeVersion, "versão do protocolo incompatível")
		return false
	}
	hello, ok := msg.(protocol.Hello)
	if err != nil || !ok {
		_ = c.conn.Close(websocket.StatusPolicyViolation, "esperado hello")
		return false
	}
	cred, err := c.authenticate(hello)
	if err != nil {
		code := protocol.CodeAuth
		if errors.Is(err, pairing.ErrRevoked) {
			code = protocol.CodeRevoked
		}
		c.reject(code, "autenticação recusada")
		return false
	}
	if a, ok := c.srv.deps.Actions.(Adopter); ok {
		a.Adopt(c.deviceID, c.srv.deps.Pairing.Predecessors(c.deviceID))
	}
	c.id = "s" + strconv.FormatUint(c.srv.nextID.Add(1), 10)
	c.out = make(chan outMsg, sendQueue)
	c.touch()
	if h := c.srv.afterAuth.Load(); h != nil {
		(*h)()
	}
	c.srv.register(c)
	c.releaseUnauth()
	// Revoke pode ter rodado entre Authenticate e register: kickDevice não
	// acharia esta sessão. Rechecar já registrada fecha a janela.
	if c.srv.deps.Pairing.IsRevoked(c.deviceID) {
		c.reject(protocol.CodeRevoked, "aparelho revogado")
		return false
	}
	w := protocol.Welcome{V: protocol.Version, Host: c.srv.cfg.Host, Cred: cred, ExecAllowed: c.srv.execAllowed()}
	if err := c.writeDirect(w); err != nil {
		return false
	}
	return true
}

// authenticate devolve a credencial nova (só no pareamento por token).
func (c *session) authenticate(h protocol.Hello) (string, error) {
	p := c.srv.deps.Pairing
	if h.Cred != "" {
		id, err := p.Authenticate(h.Cred)
		c.deviceID = id
		return "", err
	}
	cred, err := p.Redeem(h.Token, h.Device)
	if err != nil {
		return "", err
	}
	c.deviceID, err = p.Authenticate(cred)
	return cred, err
}

func (c *session) touch() { c.lastRecv.Store(c.srv.deps.Clock.Now().UnixNano()) }

// run: uma goroutine escritora, uma de vigia de inatividade, e a leitora (esta).
func (c *session) run() {
	c.goRun(c.writer)
	c.goRun(c.watchdog)
	for {
		msg, err := c.readMsg(0)
		if errors.Is(err, protocol.ErrVersion) {
			c.closeWith(protocol.Err{Code: protocol.CodeVersion, Msg: "versão incompatível"})
			c.waitClosed()
			return
		}
		if err != nil {
			return
		}
		c.touch()
		if !c.dispatch(msg) {
			return
		}
	}
}

func (c *session) goRun(fn func()) {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		fn()
	}()
}

// waitClosed espera o escritor entregar a mensagem final.
func (c *session) waitClosed() { <-c.ctx.Done() }

func (c *session) writer() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case m := <-c.out:
			ctx, cancel := context.WithTimeout(c.ctx, WriteTimeout)
			err := c.conn.Write(ctx, websocket.MessageText, m.data)
			cancel()
			if m.final {
				_ = c.conn.Close(websocket.StatusPolicyViolation, "encerrada")
				c.cancel()
				return
			}
			if err != nil {
				c.cancel()
				return
			}
		}
	}
}

// watchdog derruba a sessão sem mensagens por PingTimeout.
func (c *session) watchdog() {
	tk := c.srv.deps.Clock.NewTicker(PingInterval)
	defer tk.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-tk.C():
			idle := c.srv.deps.Clock.Now().UnixNano() - c.lastRecv.Load()
			if time.Duration(idle) >= PingTimeout {
				c.cancel()
				_ = c.conn.CloseNow()
				return
			}
		}
	}
}

// send enfileira uma mensagem; fila cheia = cliente lento, derruba a sessão.
func (c *session) send(msg any) {
	data, err := protocol.Encode(msg)
	if err != nil {
		return
	}
	select {
	case c.out <- outMsg{data: data}:
	default:
		c.cancel()
	}
}

// closeWith envia a mensagem final e fecha a conexão.
func (c *session) closeWith(msg any) {
	data, err := protocol.Encode(msg)
	if err == nil {
		select {
		case c.out <- outMsg{data: data, final: true}:
			return
		default:
		}
	}
	c.cancel()
	_ = c.conn.CloseNow()
}
