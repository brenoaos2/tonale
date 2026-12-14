package actions

import (
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	mprisPrefix = "org.mpris.MediaPlayer2."
	mprisPath   = "/org/mpris/MediaPlayer2"
	mprisPlayer = "org.mpris.MediaPlayer2.Player"
)

var mprisMethods = map[MediaCmd]string{
	MediaPlayPause: mprisPlayer + ".PlayPause",
	MediaNext:      mprisPlayer + ".Next",
	MediaPrev:      mprisPlayer + ".Previous",
}

// NewSystemMedia devolve o backend de mídia do SO (MPRIS via D-Bus, sem playerctl).
func NewSystemMedia() MediaBackend { return &MPRISBackend{} }

// MPRISBackend fala MPRIS pelo barramento de sessão.
type MPRISBackend struct {
	mu   sync.Mutex
	conn *dbus.Conn
}

func (b *MPRISBackend) bus() (*dbus.Conn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != nil && b.conn.Connected() {
		return b.conn, nil
	}
	c, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, ErrUnavailable
	}
	b.conn = c
	return c, nil
}

func (b *MPRISBackend) players(c *dbus.Conn) []string {
	var names []string
	if err := c.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		return nil
	}
	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, mprisPrefix) {
			out = append(out, n)
		}
	}
	return out
}

func (b *MPRISBackend) status(c *dbus.Conn, name string) string {
	v, err := c.Object(name, mprisPath).GetProperty(mprisPlayer + ".PlaybackStatus")
	if err != nil {
		return ""
	}
	s, _ := v.Value().(string)
	return s
}

// Available diz se há ao menos um player MPRIS.
func (b *MPRISBackend) Available() bool {
	c, err := b.bus()
	return err == nil && len(b.players(c)) > 0
}

// Send envia o comando ao player que está tocando (ou ao primeiro).
func (b *MPRISBackend) Send(cmd MediaCmd) error {
	method, ok := mprisMethods[cmd]
	if !ok {
		return ErrInvalid
	}
	c, err := b.bus()
	if err != nil {
		return err
	}
	name, ok := pickPlayer(b.players(c), func(n string) string { return b.status(c, n) })
	if !ok {
		return ErrUnavailable
	}
	return c.Object(name, mprisPath).Call(method, 0).Err
}
