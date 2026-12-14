package actions

import (
	"context"
	"strconv"
	"strings"

	"painelpc/servidor/internal/protocol"
)

// keyCode é uma tecla nos dois mundos: código virtual do Windows e keysym do X11.
type keyCode struct {
	VK     uint16
	Keysym uint32
}

// maxHotkeyParts limita os termos do atalho (4 modificadores + 1 tecla).
const maxHotkeyParts = 5

// modTable: modificadores aceitos.
var modTable = map[string]keyCode{
	"ctrl":  {0x11, 0xFFE3},
	"shift": {0x10, 0xFFE1},
	"alt":   {0x12, 0xFFE9},
	"win":   {0x5B, 0xFFEB},
}

// keyTable é a allowlist de teclas finais: letras, dígitos, F1-F24, setas e edição.
var keyTable = buildKeyTable()

func buildKeyTable() map[string]keyCode {
	t := map[string]keyCode{
		"left": {0x25, 0xFF51}, "up": {0x26, 0xFF52}, "right": {0x27, 0xFF53}, "down": {0x28, 0xFF54},
		"plus": {0xBB, 0x2B}, "enter": {0x0D, 0xFF0D}, "esc": {0x1B, 0xFF1B}, "tab": {0x09, 0xFF09}, "space": {0x20, 0x20},
		"backspace": {0x08, 0xFF08}, "delete": {0x2E, 0xFFFF}, "insert": {0x2D, 0xFF63},
		"home": {0x24, 0xFF50}, "end": {0x23, 0xFF57}, "pageup": {0x21, 0xFF55}, "pagedown": {0x22, 0xFF56},
	}
	for c := 'a'; c <= 'z'; c++ {
		t[string(c)] = keyCode{uint16(c-'a') + 0x41, uint32(c)}
	}
	for c := '0'; c <= '9'; c++ {
		t[string(c)] = keyCode{uint16(c), uint32(c)}
	}
	for n := 1; n <= 24; n++ {
		t["f"+strconv.Itoa(n)] = keyCode{uint16(0x6F + n), uint32(0xFFBD + n)}
	}
	return t
}

// Combo é um atalho já validado: modificadores (únicos) e uma tecla final, em minúsculas.
type Combo struct {
	Mods []string
	Key  string
}

// ParseHotkey valida a gramática `mod+mod+tecla` por allowlist (sem espaços, sem
// vazios, no máximo um de cada modificador, exatamente uma tecla final).
func ParseHotkey(s string) (Combo, error) {
	parts := strings.Split(strings.ToLower(s), "+")
	if len(parts) < 1 || len(parts) > maxHotkeyParts {
		return Combo{}, ErrInvalid
	}
	last := parts[len(parts)-1]
	if _, ok := keyTable[last]; !ok {
		return Combo{}, ErrInvalid
	}
	mods := parts[:len(parts)-1]
	if !validMods(mods) {
		return Combo{}, ErrInvalid
	}
	return Combo{Mods: mods, Key: last}, nil
}

func validMods(mods []string) bool {
	seen := map[string]bool{}
	for _, m := range mods {
		if _, ok := modTable[m]; !ok || seen[m] {
			return false
		}
		seen[m] = true
	}
	return true
}

// HotkeyBackend envia o atalho ao SO.
type HotkeyBackend interface {
	Press(c Combo) error
	Available() bool
}

// HotkeyExecutor implementa o kind hotkey.
type HotkeyExecutor struct{ Backend HotkeyBackend }

// Kind implementa Executor.
func (HotkeyExecutor) Kind() string { return KindHotkey }

// Run implementa Executor.
func (h HotkeyExecutor) Run(_ context.Context, a Action, _ *float64, _ bool) error {
	c, err := ParseHotkey(a.Params[paramKeys])
	if err != nil {
		return err
	}
	if !h.Backend.Available() {
		return ErrUnavailable
	}
	return h.Backend.Press(c)
}

// State implementa Executor: indisponível quando o SO não permite injetar teclas (Wayland).
func (h HotkeyExecutor) State(Action) (protocol.State, bool) {
	return protocol.State{}, h.Backend.Available()
}

// isWayland: sessão Wayland (XDG_SESSION_TYPE ou WAYLAND_DISPLAY), mesmo com DISPLAY
// do XWayland: XTEST só entrega teclas a clientes X, não a janelas Wayland nativas.
func isWayland(getenv func(string) string) bool {
	return strings.EqualFold(getenv("XDG_SESSION_TYPE"), "wayland") || getenv("WAYLAND_DISPLAY") != ""
}

// pressSequence aperta as teclas em ordem e solta as já apertadas em ordem inversa,
// mesmo se um envio falhar no meio (nunca deixa modificador preso).
func pressSequence(codes []byte, send func(release bool, code byte) error) (err error) {
	pressed := 0
	defer func() {
		for i := pressed - 1; i >= 0; i-- {
			if rerr := send(true, codes[i]); rerr != nil && err == nil {
				err = rerr
			}
		}
	}()
	for _, c := range codes {
		if err = send(false, c); err != nil {
			return err
		}
		pressed++
	}
	return nil
}
