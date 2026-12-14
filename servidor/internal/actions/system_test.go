package actions

import (
	"context"
	"reflect"
	"testing"
)

type fakeKeys struct{ pressed []Combo }

func (f *fakeKeys) Press(c Combo) error { f.pressed = append(f.pressed, c); return nil }
func (*fakeKeys) Available() bool       { return true }

func TestA11yUsesTheOnOrOffShortcut(t *testing.T) {
	a := Action{Item: "a11y:magnifier"}
	for _, c := range []struct {
		procs []Proc
		want  string
	}{{nil, "win+plus"}, {[]Proc{{Name: "Magnify.exe"}}, "win+esc"}} {
		keys := &fakeKeys{}
		x := A11yExecutor{Keys: keys, Procs: fakeProcs{c.procs}}
		if err := x.Run(context.Background(), a, nil, false); err != nil {
			t.Fatal(err)
		}
		want, err := ParseHotkey(c.want)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(keys.pressed, []Combo{want}) {
			t.Errorf("%s: %+v", c.want, keys.pressed)
		}
	}
	for _, f := range a11yFeatures {
		if _, err := ParseHotkey(f.on); err != nil {
			t.Errorf("%s: %v", f.on, err)
		}
	}
}

type fakeMic struct {
	mics  []Mic
	set   string
	muted bool
}

func (f *fakeMic) Mics() ([]Mic, error)          { return f.mics, nil }
func (f *fakeMic) SetDefaultMic(id string) error { f.set = id; return nil }
func (f *fakeMic) MicMuted() (bool, error)       { return f.muted, nil }
func (f *fakeMic) SetMicMuted(m bool) error      { f.muted = m; return nil }

func TestMicSwitchAndMute(t *testing.T) {
	b := &fakeMic{mics: []Mic{{ID: "{a}", Name: "Headset", Default: true}, {ID: "{b}", Name: "Webcam"}}}
	items := MicCatalog{b}.Items()
	if len(items) != 3 || items[2].Label != "Webcam" {
		t.Fatalf("items = %+v", items)
	}
	ctx := context.Background()
	x := MicExecutor{b}
	other := Action{Item: items[2].Item}
	if st, ok := x.State(other); !ok || st.Active {
		t.Fatalf("state = %+v %v", st, ok)
	}
	if err := x.Run(ctx, other, nil, false); err != nil || b.set != "{b}" {
		t.Fatalf("set = %q %v", b.set, err)
	}
	m := MicMuteExecutor{b}
	if err := m.Run(ctx, Action{}, nil, false); err != nil || !b.muted {
		t.Fatal("deveria mutar")
	}
}

func TestPowerArgvIsFixed(t *testing.T) {
	win := NewPowerExecutor(nil, "windows", `C:\Windows`)
	got, ok := win.argv(itemShutdown)
	if !ok || !reflect.DeepEqual(got, []string{`C:\Windows\System32\shutdown.exe`, "/s", "/t", "0"}) {
		t.Fatalf("argv = %v", got)
	}
	got, _ = NewPowerExecutor(nil, "linux", "").argv(itemRestart)
	if !reflect.DeepEqual(got, []string{"systemctl", "reboot"}) {
		t.Fatalf("argv = %v", got)
	}
	got, ok = win.argv(itemWSL)
	if !ok || !reflect.DeepEqual(got, []string{`C:\Windows\System32\wsl.exe`, "--shutdown"}) {
		t.Fatalf("wsl = %v", got)
	}
	if _, ok := win.argv("power:outro"); ok {
		t.Fatal("item desconhecido")
	}
	if catalogKinds[KindPower] {
		t.Fatal("energia tem de exigir aprovação no PC")
	}
}
