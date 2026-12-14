package actions

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestParseHotkeyAllowlist(t *testing.T) {
	ok := []string{"ctrl+shift+m", "F1", "f24", "alt+tab", "a", "7", "ctrl+left", "win+d", "ctrl+alt+delete", "Ctrl+Shift+M", "pageup", "space"}
	for _, s := range ok {
		if _, err := ParseHotkey(s); err != nil {
			t.Errorf("%q deveria valer: %v", s, err)
		}
	}
	bad := []string{"", "ctrl", "ctrl+", "+a", "ctrl+ctrl+a", "a+b", "f25", "f0", "ctrl+shift+m;rm", "ctrl + a", "ctrl+é", "ctrl+\x00", "ctrl+a ", "volumeup", "ctrl+f1+f2", "a++b"}
	for _, s := range bad {
		if _, err := ParseHotkey(s); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q deveria ser recusado, err=%v", s, err)
		}
	}
	long := "ctrl+alt+shift+win+a+a"
	if _, err := ParseHotkey(long); err == nil {
		t.Error("excesso de teclas aceito")
	}
}

type fakeHotkey struct {
	avail bool
	got   []Combo
}

func (f *fakeHotkey) Available() bool { return f.avail }
func (f *fakeHotkey) Press(c Combo) error {
	f.got = append(f.got, c)
	return nil
}

func hotkeyAction(keys string) Action {
	return Action{ID: "h", Kind: KindHotkey, Item: KindHotkey, Params: map[string]string{paramKeys: keys}}
}

func TestHotkeyExecutorPressesParsedCombo(t *testing.T) {
	fb := &fakeHotkey{avail: true}
	x := HotkeyExecutor{Backend: fb}
	if err := x.Run(context.Background(), hotkeyAction("Ctrl+Shift+M"), nil, false); err != nil {
		t.Fatal(err)
	}
	if len(fb.got) != 1 || fb.got[0].Key != "m" || len(fb.got[0].Mods) != 2 {
		t.Fatalf("combo=%+v", fb.got)
	}
	if err := x.Run(context.Background(), hotkeyAction("rm -rf"), nil, false); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err=%v", err)
	}
	if _, ok := x.State(hotkeyAction("a")); !ok {
		t.Fatal("estado deveria estar disponível")
	}
}

func TestHotkeyUnavailableOnWayland(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for name, m := range map[string]map[string]string{
		"wayland display":         {"WAYLAND_DISPLAY": "wayland-0"},
		"session wayland":         {"XDG_SESSION_TYPE": "wayland"},
		"xwayland com DISPLAY":    {"WAYLAND_DISPLAY": "w", "DISPLAY": ":0"},
		"session wayland+DISPLAY": {"XDG_SESSION_TYPE": "Wayland", "DISPLAY": ":0"},
	} {
		if !isWayland(env(m)) {
			t.Errorf("%s deveria ser Wayland", name)
		}
	}
	if isWayland(env(map[string]string{"DISPLAY": ":0", "XDG_SESSION_TYPE": "x11"})) || isWayland(env(map[string]string{"DISPLAY": ":0"})) {
		t.Error("X11 puro não é Wayland")
	}
	fb := &fakeHotkey{avail: false}
	x := HotkeyExecutor{Backend: fb}
	if err := x.Run(context.Background(), hotkeyAction("a"), nil, false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
	if _, ok := x.State(hotkeyAction("a")); ok {
		t.Fatal("State deveria ser indisponível")
	}
	if len(fb.got) != 0 {
		t.Fatal("não deveria apertar teclas")
	}
}

func TestX11KeysymTableComplete(t *testing.T) {
	for _, s := range []string{"a", "z", "0", "9", "f1", "f24", "up", "enter", "esc", "space"} {
		k, ok := keyTable[s]
		if !ok || k.Keysym == 0 || k.VK == 0 {
			t.Errorf("tecla %q sem mapeamento: %+v", s, k)
		}
	}
}

func TestX11IntegrationXvfb(t *testing.T) {
	path, err := exec.LookPath("Xvfb")
	if err != nil {
		t.Skip("Xvfb ausente")
	}
	runX11Integration(t, path)
}

func runX11Integration(t *testing.T, xvfb string) {
	t.Helper()
	// TCP evita depender de /tmp/.X11-unix gravável (ex.: WSLg).
	cmd := exec.Command(xvfb, ":97", "-screen", "0", "320x200x24", "-nolisten", "unix", "-listen", "tcp")
	if err := cmd.Start(); err != nil {
		t.Skip("Xvfb não iniciou:", err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	disp := "127.0.0.1:97"
	t.Setenv("DISPLAY", disp)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if !waitTCP("127.0.0.1:6097", 5*time.Second) {
		t.Skip("Xvfb não aceitou conexão TCP (ambiente)")
	}
	if err := pressOnce(NewSystemHotkey()); err != nil {
		t.Fatalf("Press falhou com X disponível (DISPLAY=%s): %v", os.Getenv("DISPLAY"), err)
	}
}

func waitTCP(addr string, d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if c, err := net.Dial("tcp", addr); err == nil {
			_ = c.Close()
			return true
		}
	}
	return false
}

func pressOnce(b HotkeyBackend) error {
	c, err := ParseHotkey("ctrl+shift+m")
	if err != nil {
		return err
	}
	return b.Press(c)
}

func TestPressSequenceReleasesModifiersOnFailure(t *testing.T) {
	var log []string
	send := func(release bool, code byte) error {
		k := "down"
		if release {
			k = "up"
		}
		log = append(log, k+itoa(int(code)))
		if !release && code == 3 {
			return errors.New("falha")
		}
		return nil
	}
	if err := pressSequence([]byte{1, 2, 3}, send); err == nil {
		t.Fatal("deveria falhar")
	}
	want := "down1 down2 down3 up2 up1"
	if got := strings.Join(log, " "); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	log = nil
	if err := pressSequence([]byte{1, 2}, send); err != nil || strings.Join(log, " ") != "down1 down2 up2 up1" {
		t.Fatalf("err=%v log=%v", err, log)
	}
}
