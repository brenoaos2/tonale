package transport

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/protocol"
)

type liveURLExe struct {
	mu     sync.Mutex
	active bool
}

func (l *liveURLExe) Kind() string { return actions.KindURL }
func (l *liveURLExe) Run(context.Context, actions.Action, *float64, bool) error {
	return nil
}
func (l *liveURLExe) State(actions.Action) (protocol.State, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return protocol.State{Active: l.active}, true
}
func (l *liveURLExe) set(v bool) { l.mu.Lock(); l.active = v; l.mu.Unlock() }

// liveTickers conta tickers ainda não parados.
type liveTickers struct {
	clock.Clock
	live atomic.Int32
}

type countedTicker struct {
	clock.Ticker
	n    *atomic.Int32
	once sync.Once
}

func (c *countedTicker) Stop() { c.once.Do(func() { c.n.Add(-1) }); c.Ticker.Stop() }

func (l *liveTickers) NewTicker(d time.Duration) clock.Ticker {
	l.live.Add(1)
	return &countedTicker{Ticker: l.Clock.NewTicker(d), n: &l.live}
}

type deckEnv struct {
	*env
	svc  *actions.Service
	appr *actions.Approvals
	exe  *liveURLExe
	tk   *liveTickers
}

func newDeckEnv(t *testing.T) *deckEnv {
	t.Helper()
	reg, err := actions.NewFileRegistry(filepath.Join(t.TempDir(), "a.json"))
	if err != nil {
		t.Fatal(err)
	}
	exe := &liveURLExe{}
	appr := actions.NewApprovals(reg)
	svc := actions.NewService(reg, ownerCat{}, []actions.Executor{exe}, appr)
	e := newEnvActions(t, nil, svc)
	tk := &liveTickers{Clock: e.clk}
	svc.SetClock(tk)
	return &deckEnv{env: e, svc: svc, appr: appr, exe: exe, tk: tk}
}

// newAction cria e aprova uma ação do aparelho c.
func (d *deckEnv) newAction(t *testing.T, c *websocket.Conn) string {
	t.Helper()
	send(t, c, `{"t":"create","v":3,"item":"url","params":{"url":"https://x.com"}}`)
	p, ok := recv(t, c).(protocol.Pending)
	if !ok {
		t.Fatal("esperava pending")
	}
	if err := d.appr.Approve(p.ID); err != nil {
		t.Fatal(err)
	}
	drainApproval(t, c)
	return p.ID
}

// drainApproval consome o approved e o delta empurrados após a aprovação.
func drainApproval(t *testing.T, c *websocket.Conn) {
	t.Helper()
	if _, ok := recv(t, c).(protocol.Approved); !ok {
		t.Fatal("esperava approved")
	}
	if st, ok := recv(t, c).(protocol.States); !ok || st.Full {
		t.Fatalf("esperava delta de states: %+v", st)
	}
}

func subDeck(t *testing.T, c *websocket.Conn) protocol.States {
	t.Helper()
	send(t, c, `{"t":"sub","v":3,"topic":"deck"}`)
	st, ok := recv(t, c).(protocol.States)
	if !ok {
		t.Fatal("esperava states")
	}
	return st
}

// expectNothingPending prova que nada ficou enfileirado: o próximo é o pong.
func expectNothingPending(t *testing.T, c *websocket.Conn) {
	t.Helper()
	send(t, c, `{"t":"ping","v":3}`)
	if m := recv(t, c); !isPong(m) {
		t.Fatalf("mensagem indevida: %+v", m)
	}
}

func (d *deckEnv) waitTickers(t *testing.T, want int32) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for d.tk.live.Load() != want {
		if time.Now().After(deadline) {
			t.Fatalf("tickers vivos = %d, esperava %d", d.tk.live.Load(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestFullSnapshotOnSubscribeThenDeltas(t *testing.T) {
	d := newDeckEnv(t)
	c, _ := d.pairNew("um")
	id := d.newAction(t, c)
	full := subDeck(t, c)
	if !full.Full || len(full.Map) != 1 || full.Map[id].Active {
		t.Fatalf("snapshot: %+v", full)
	}
	d.exe.set(true)
	d.clk.Advance(time.Second)
	delta, ok := recv(t, c).(protocol.States)
	if !ok || delta.Full || len(delta.Map) != 1 || !delta.Map[id].Active {
		t.Fatalf("delta: %+v", delta)
	}
}

func TestApprovalPushOnlyToOwner(t *testing.T) {
	d := newDeckEnv(t)
	c1, _ := d.pairNew("dono") // sem aba do deck assinada
	c2, _ := d.pairNew("outro")
	subDeck(t, c2)
	send(t, c1, `{"t":"create","v":3,"item":"url","params":{"url":"https://x.com"}}`)
	p, _ := recv(t, c1).(protocol.Pending)
	if err := d.appr.Approve(p.ID); err != nil {
		t.Fatal(err)
	}
	drainApproval(t, c1)

	send(t, c1, `{"t":"create","v":3,"item":"url","params":{"url":"https://y.com"}}`)
	p2, _ := recv(t, c1).(protocol.Pending)
	if err := d.appr.Reject(p2.ID); err != nil {
		t.Fatal(err)
	}
	if r, ok := recv(t, c1).(protocol.Rejected); !ok || r.ID != p2.ID {
		t.Fatalf("esperava rejected: %+v", r)
	}
	if st, ok := recv(t, c1).(protocol.States); !ok || st.Map[p2.ID].Approval != protocol.ApprovalRejected {
		t.Fatalf("delta: %+v", st)
	}
	expectNothingPending(t, c2)
}

func TestStatePushesNeverCrossDevices(t *testing.T) {
	d := newDeckEnv(t)
	c1, _ := d.pairNew("um")
	c2, _ := d.pairNew("dois")
	id1 := d.newAction(t, c1)
	id2 := d.newAction(t, c2)
	subDeck(t, c1)
	subDeck(t, c2)
	d.exe.set(true)
	d.clk.Advance(time.Second)
	for c, want := range map[*websocket.Conn]string{c1: id1, c2: id2} {
		st, ok := recv(t, c).(protocol.States)
		if !ok || len(st.Map) != 1 {
			t.Fatalf("delta: %+v", st)
		}
		if _, mine := st.Map[want]; !mine {
			t.Fatalf("delta sem a própria ação: %+v", st)
		}
		expectNothingPending(t, c)
	}
}

func TestNoPollingUntilDeckSubscribedAndStopsOnUnsub(t *testing.T) {
	d := newDeckEnv(t)
	c, _ := d.pairNew("um")
	d.newAction(t, c)
	d.waitTickers(t, 0)
	subDeck(t, c)
	d.waitTickers(t, 1)
	send(t, c, `{"t":"unsub","v":3,"topic":"deck"}`)
	d.waitTickers(t, 0)
}

func TestRevokeStopsDeckSubscription(t *testing.T) {
	d := newDeckEnv(t)
	c, cred := d.pairNew("um")
	subDeck(t, c)
	d.waitTickers(t, 1)
	id, err := d.pair.Authenticate(cred)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.pair.Revoke(id); err != nil {
		t.Fatal(err)
	}
	expectClosed(t, c)
	d.waitTickers(t, 0)
}

func TestDisconnectStopsDeckSubscription(t *testing.T) {
	d := newDeckEnv(t)
	c, _ := d.pairNew("um")
	subDeck(t, c)
	d.waitTickers(t, 1)
	d.clk.Advance(PingTimeout + PingInterval) // ping timeout derruba a sessão
	expectClosed(t, c)
	d.waitTickers(t, 0)
}

func isPong(m any) bool { _, ok := m.(protocol.Pong); return ok }
