package actions

import (
	"errors"
	"os"
	"slices"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const (
	wmIconicState  = 3
	sourcePager    = 2 // o gerenciador de janelas atende sem "roubo de foco"
	clientMsgWidth = 32
)

// X11Windows fala com o gerenciador de janelas pelas propriedades EWMH.
type X11Windows struct{}

// NewSystemWindows devolve o gerenciador de janelas do SO; nil fora do X11.
func NewSystemWindows() WindowManager {
	if os.Getenv("DISPLAY") == "" || isWayland(os.Getenv) {
		return nil
	}
	return X11Windows{}
}

type xSession struct {
	conn *xgb.Conn
	root xproto.Window
}

func withX(f func(xSession) error) error {
	conn, err := xgb.NewConn()
	if err != nil {
		return errors.Join(ErrNoFocus, err)
	}
	defer conn.Close()
	return f(xSession{conn, xproto.Setup(conn).DefaultScreen(conn).Root})
}

func (s xSession) atom(name string) (xproto.Atom, error) {
	r, err := xproto.InternAtom(s.conn, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0, err
	}
	return r.Atom, nil
}

// values lê uma propriedade de 32 bits (lista de janelas, PID...).
func (s xSession) values(w xproto.Window, name string) ([]uint32, error) {
	atom, err := s.atom(name)
	if err != nil {
		return nil, err
	}
	r, err := xproto.GetProperty(s.conn, false, w, atom, xproto.GetPropertyTypeAny, 0, 1<<16).Reply()
	if err != nil || r.Format != clientMsgWidth {
		return nil, err
	}
	out := make([]uint32, len(r.Value)/4)
	for i := range out {
		out[i] = xgb.Get32(r.Value[i*4:])
	}
	return out, nil
}

func (s xSession) belongs(w xproto.Window, pids []int) bool {
	v, err := s.values(w, "_NET_WM_PID")
	return err == nil && len(v) > 0 && slices.Contains(pids, int(v[0]))
}

// IsFront implementa WindowManager.
func (X11Windows) IsFront(pids []int) (front bool) {
	_ = withX(func(s xSession) error {
		active, err := s.values(s.root, "_NET_ACTIVE_WINDOW")
		front = err == nil && len(active) > 0 && s.belongs(xproto.Window(active[0]), pids)
		return err
	})
	return front
}

// Find implementa WindowManager: a ativa, senão a mais alta da pilha.
func (X11Windows) Find(pids []int) (win Window, found bool, err error) {
	err = withX(func(s xSession) error {
		active, err := s.values(s.root, "_NET_ACTIVE_WINDOW")
		if err != nil {
			return err
		}
		if len(active) > 0 && s.belongs(xproto.Window(active[0]), pids) {
			win, found = Window{ID: uint64(active[0]), Front: true}, true
			return nil
		}
		win, found, err = s.topmost(pids)
		return err
	})
	return win, found, err
}

func (s xSession) topmost(pids []int) (Window, bool, error) {
	list, err := s.values(s.root, "_NET_CLIENT_LIST_STACKING")
	if err != nil {
		return Window{}, false, err
	}
	for i := len(list) - 1; i >= 0; i-- {
		if s.belongs(xproto.Window(list[i]), pids) {
			return Window{ID: uint64(list[i])}, true, nil
		}
	}
	return Window{}, false, nil
}

// send entrega um ClientMessage ao gerenciador de janelas.
func (s xSession) send(w Window, name string, data0 uint32) error {
	atom, err := s.atom(name)
	if err != nil {
		return err
	}
	ev := xproto.ClientMessageEvent{
		Format: clientMsgWidth,
		Window: xproto.Window(w.ID),
		Type:   atom,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{data0, 0, 0, 0, 0}),
	}
	mask := uint32(xproto.EventMaskSubstructureRedirect | xproto.EventMaskSubstructureNotify)
	return xproto.SendEventChecked(s.conn, false, s.root, mask, string(ev.Bytes())).Check()
}

// Activate implementa WindowManager.
func (X11Windows) Activate(w Window) error {
	return withX(func(s xSession) error { return s.send(w, "_NET_ACTIVE_WINDOW", sourcePager) })
}

// Minimize implementa WindowManager.
func (X11Windows) Minimize(w Window) error {
	return withX(func(s xSession) error { return s.send(w, "WM_CHANGE_STATE", wmIconicState) })
}
