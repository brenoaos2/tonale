package actions

import (
	"os/exec"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// Sem gerenciador de janelas no Xvfb: o teste publica as propriedades que um
// gerenciador publicaria e lê os pedidos que ele receberia.
func TestX11WindowsFindAndRequests(t *testing.T) {
	path, err := exec.LookPath("Xvfb")
	if err != nil {
		t.Skip("Xvfb ausente")
	}
	cmd := exec.Command(path, ":98", "-screen", "0", "320x200x24", "-nolisten", "unix", "-listen", "tcp")
	if err := cmd.Start(); err != nil {
		t.Skip("Xvfb não iniciou:", err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	t.Setenv("DISPLAY", "127.0.0.1:98")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if !waitTCP("127.0.0.1:6098", 5*time.Second) {
		t.Skip("Xvfb não aceitou conexão TCP (ambiente)")
	}
	conn, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	s := xSession{conn, root}
	mask := []uint32{uint32(xproto.EventMaskSubstructureNotify)}
	if err := xproto.ChangeWindowAttributesChecked(conn, root, xproto.CwEventMask, mask).Check(); err != nil {
		t.Fatal(err)
	}
	below, above, other := newWindow(t, s, 100), newWindow(t, s, 100), newWindow(t, s, 200)
	setProp(t, s, root, "_NET_CLIENT_LIST_STACKING", below, above, other)
	setProp(t, s, root, "_NET_ACTIVE_WINDOW", other)

	wm := NewSystemWindows()
	win, ok, err := wm.Find([]int{100})
	if err != nil || !ok || win != (Window{ID: uint64(above)}) {
		t.Fatalf("deveria achar a mais alta: %+v %v %v", win, ok, err)
	}
	if _, ok, _ := wm.Find([]int{999}); ok {
		t.Fatal("pid sem janela")
	}
	setProp(t, s, root, "_NET_ACTIVE_WINDOW", below)
	if win, _, _ := wm.Find([]int{100}); win != (Window{ID: uint64(below), Front: true}) {
		t.Fatalf("a ativa do app vale como frente: %+v", win)
	}
	for name, do := range map[string]func(Window) error{
		"_NET_ACTIVE_WINDOW": wm.Activate,
		"WM_CHANGE_STATE":    wm.Minimize,
	} {
		if err := do(Window{ID: uint64(above)}); err != nil {
			t.Fatal(err)
		}
		assertClientMessage(t, s, name, above)
	}
}

func newWindow(t *testing.T, s xSession, pid uint32) uint32 {
	t.Helper()
	id, err := xproto.NewWindowId(s.conn)
	if err != nil {
		t.Fatal(err)
	}
	screen := xproto.Setup(s.conn).DefaultScreen(s.conn)
	if err := xproto.CreateWindowChecked(s.conn, screen.RootDepth, id, s.root, 0, 0, 10, 10, 0,
		xproto.WindowClassInputOutput, screen.RootVisual, 0, nil).Check(); err != nil {
		t.Fatal(err)
	}
	setProp(t, s, id, "_NET_WM_PID", pid)
	return uint32(id)
}

func setProp(t *testing.T, s xSession, w xproto.Window, name string, values ...uint32) {
	t.Helper()
	atom, err := s.atom(name)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4*len(values))
	for i, v := range values {
		xgb.Put32(buf[i*4:], v)
	}
	if err := xproto.ChangePropertyChecked(s.conn, xproto.PropModeReplace, w, atom,
		xproto.AtomCardinal, 32, uint32(len(values)), buf).Check(); err != nil {
		t.Fatal(err)
	}
}

func assertClientMessage(t *testing.T, s xSession, name string, window uint32) {
	t.Helper()
	want, err := s.atom(name)
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		ev, _ := s.conn.PollForEvent()
		if m, ok := ev.(xproto.ClientMessageEvent); ok && m.Type == want && uint32(m.Window) == window {
			return
		}
	}
	t.Fatalf("pedido %s não chegou", name)
}
