package actions

import (
	"errors"
	"os"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

const (
	xKeyPress   = 2
	xKeyRelease = 3
)

// X11Hotkey injeta teclas pela extensão XTEST. Conecta a cada atalho (barato e sem
// estado: sobrevive a reinício do servidor X).
type X11Hotkey struct{}

// NewSystemHotkey devolve o backend de atalhos do SO.
func NewSystemHotkey() HotkeyBackend { return X11Hotkey{} }

// Available: precisa de DISPLAY e não pode ser Wayland puro.
func (X11Hotkey) Available() bool {
	return os.Getenv("DISPLAY") != "" && !isWayland(os.Getenv)
}

// Press aperta os modificadores, a tecla, e solta tudo em ordem inversa.
func (x X11Hotkey) Press(c Combo) error {
	if !x.Available() {
		return ErrUnavailable
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return errors.Join(ErrUnavailable, err)
	}
	defer conn.Close()
	if err := xtest.Init(conn); err != nil {
		return errors.Join(ErrUnavailable, err)
	}
	codes, err := resolveKeycodes(conn, c)
	if err != nil {
		return err
	}
	return sendSequence(conn, codes)
}

// resolveKeycodes traduz o combo em keycodes X, modificadores primeiro, tecla por último.
func resolveKeycodes(conn *xgb.Conn, c Combo) ([]byte, error) {
	setup := xproto.Setup(conn)
	lo, hi := setup.MinKeycode, setup.MaxKeycode
	m, err := xproto.GetKeyboardMapping(conn, lo, byte(hi-lo+1)).Reply()
	if err != nil {
		return nil, err
	}
	syms := make([]uint32, 0, len(c.Mods)+1)
	for _, mod := range c.Mods {
		syms = append(syms, modTable[mod].Keysym)
	}
	syms = append(syms, keyTable[c.Key].Keysym)
	out := make([]byte, 0, len(syms))
	for _, s := range syms {
		code, ok := findKeycode(m, lo, s)
		if !ok {
			return nil, ErrUnavailable
		}
		out = append(out, code)
	}
	return out, nil
}

// findKeycode procura o keysym nas colunas do mapa de teclado.
func findKeycode(m *xproto.GetKeyboardMappingReply, lo xproto.Keycode, sym uint32) (byte, bool) {
	per := int(m.KeysymsPerKeycode)
	for i, ks := range m.Keysyms {
		if uint32(ks) == sym && i%per < 2 {
			return byte(int(lo) + i/per), true
		}
	}
	return 0, false
}

func sendSequence(conn *xgb.Conn, codes []byte) error {
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	return pressSequence(codes, func(release bool, code byte) error {
		kind := byte(xKeyPress)
		if release {
			kind = xKeyRelease
		}
		return xtest.FakeInputChecked(conn, kind, code, 0, root, 0, 0, 0).Check()
	})
}
