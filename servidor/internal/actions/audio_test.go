package actions

import (
	"context"
	"errors"
	"math"
	"testing"

	"painelpc/servidor/internal/protocol"
)

type fakeAudio struct {
	avail    bool
	vol      float64
	muted    bool
	sessions []AudioSession
	setCalls []string
}

func (f *fakeAudio) Available() bool                   { return f.avail }
func (f *fakeAudio) Volume() (float64, error)          { return f.vol, nil }
func (f *fakeAudio) Muted() (bool, error)              { return f.muted, nil }
func (f *fakeAudio) SetMuted(m bool) error             { f.muted = m; return nil }
func (f *fakeAudio) Sessions() ([]AudioSession, error) { return f.sessions, nil }
func (f *fakeAudio) SetVolume(v float64) error         { f.vol = v; return nil }
func (f *fakeAudio) SetSessionVolume(proc string, v float64) error {
	f.setCalls = append(f.setCalls, proc+"="+itoa(int(v)))
	return nil
}

func f64(v float64) *float64 { return &v }

func TestVolumeClampedTo0to100(t *testing.T) {
	cases := []struct{ in, want float64 }{{-5, 0}, {0, 0}, {42, 42}, {100, 100}, {250, 100}, {math.Inf(1), 100}, {math.Inf(-1), 0}}
	for _, c := range cases {
		fb := &fakeAudio{avail: true}
		x := VolumeExecutor{Backend: fb}
		if err := x.Run(context.Background(), Action{Kind: KindVolume}, f64(c.in), false); err != nil {
			t.Fatal(err)
		}
		if fb.vol != c.want {
			t.Errorf("in=%v vol=%v want %v", c.in, fb.vol, c.want)
		}
	}
	x := VolumeExecutor{Backend: &fakeAudio{avail: true}}
	if err := x.Run(context.Background(), Action{}, nil, false); !errors.Is(err, ErrInvalid) {
		t.Errorf("sem arg: %v", err)
	}
	if err := x.Run(context.Background(), Action{}, f64(math.NaN()), false); !errors.Is(err, ErrInvalid) {
		t.Errorf("NaN: %v", err)
	}
}

func TestMuteToggles(t *testing.T) {
	fb := &fakeAudio{avail: true, vol: 30}
	x := MuteExecutor{Backend: fb}
	ctx := context.Background()
	_ = x.Run(ctx, Action{Kind: KindMute}, nil, false)
	if !fb.muted {
		t.Fatal("deveria mudar para mudo")
	}
	st, ok := x.State(Action{})
	if !ok || !st.Active || st.Value == nil || *st.Value != 30 {
		t.Fatalf("state=%+v ok=%v", st, ok)
	}
	_ = x.Run(ctx, Action{Kind: KindMute}, nil, false)
	if fb.muted {
		t.Fatal("deveria desmutar")
	}
}

func TestVolumeStateAndUnavailable(t *testing.T) {
	fb := &fakeAudio{avail: true, vol: 55, muted: true}
	st, ok := VolumeExecutor{Backend: fb}.State(Action{})
	if !ok || !st.Active || *st.Value != 55 {
		t.Fatalf("%+v %v", st, ok)
	}
	fb.avail = false
	if _, ok := (VolumeExecutor{Backend: fb}).State(Action{}); ok {
		t.Fatal("deveria estar indisponível")
	}
	if err := (MuteExecutor{Backend: fb}).Run(context.Background(), Action{}, nil, false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
}

func appVolFixture() (*fakeAudio, AppVolumeExecutor, Action) {
	fb := &fakeAudio{avail: true, sessions: []AudioSession{{Proc: "firefox", Volume: 80}, {Proc: "spotify", Volume: 20}}}
	idx := fakeIndex{
		"app:ff":   {ID: "app:ff", ProcNames: []string{"firefox", "firefox-bin"}},
		"app:calc": {ID: "app:calc", ProcNames: []string{"calc"}},
	}
	x := AppVolumeExecutor{Backend: fb, Index: idx}
	return fb, x, Action{Kind: KindAppVolume, Params: map[string]string{paramApp: "app:ff"}}
}

func TestAppVolumeSetsMatchingSessionClamped(t *testing.T) {
	fb, x, a := appVolFixture()
	if err := x.Run(context.Background(), a, f64(150), false); err != nil {
		t.Fatal(err)
	}
	if len(fb.setCalls) != 1 || fb.setCalls[0] != "firefox=100" {
		t.Fatalf("calls=%v", fb.setCalls)
	}
	st, ok := x.State(a)
	if !ok || st.Value == nil || *st.Value != 80 {
		t.Fatalf("state=%+v ok=%v", st, ok)
	}
}

func TestAppVolumeUnavailableWhenNoSession(t *testing.T) {
	fb, x, a := appVolFixture()
	a.Params[paramApp] = "app:calc"
	if err := x.Run(context.Background(), a, f64(10), false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
	if _, ok := x.State(a); ok {
		t.Fatal("State deveria ser indisponível")
	}
	a.Params[paramApp] = "app:desconhecido"
	if err := x.Run(context.Background(), a, f64(10), false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("app fora do catálogo: %v", err)
	}
	if len(fb.setCalls) != 0 {
		t.Fatal("não deveria alterar nada")
	}
}

type fakeAppSource struct{ items []protocol.CatalogItem }

func (f fakeAppSource) Items() []protocol.CatalogItem { return f.items }

func TestAudioCatalogListsAppsWithSessions(t *testing.T) {
	fb, _, _ := appVolFixture()
	src := fakeAppSource{items: []protocol.CatalogItem{
		{Item: "app:ff", Label: "Firefox", Kind: KindApp}, {Item: "app:calc", Label: "Calc", Kind: KindApp},
	}}
	idx := fakeIndex{"app:ff": {ProcNames: []string{"firefox"}}, "app:calc": {ProcNames: []string{"calc"}}}
	c := AudioCatalog{Backend: fb, Apps: src, Index: idx}
	items := c.Items()
	kinds := map[string]bool{}
	for _, it := range items {
		kinds[it.Kind] = it.Available
	}
	if !kinds[KindVolume] || !kinds[KindMute] || !kinds[KindAppVolume] {
		t.Fatalf("itens=%+v", items)
	}
	apps := c.ActiveApps()
	if len(apps) != 1 || apps[0].Item != "app:ff" {
		t.Fatalf("apps=%+v", apps)
	}
}
