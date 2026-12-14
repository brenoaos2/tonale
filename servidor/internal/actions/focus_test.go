package actions

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/protocol"
)

type fakeWM struct {
	win   Window
	found bool
	calls []string
	pids  []int
	err   error
}

func (f *fakeWM) Find(pids []int) (Window, bool, error) {
	f.pids = pids
	return f.win, f.found, f.err
}

func (f *fakeWM) IsFront([]int) bool { return f.found && f.win.Front }

func (f *fakeWM) Activate(w Window) error {
	f.calls = append(f.calls, "activate:"+strconv.FormatUint(w.ID, 10))
	return nil
}

func (f *fakeWM) Minimize(w Window) error {
	f.calls = append(f.calls, "minimize:"+strconv.FormatUint(w.ID, 10))
	return nil
}

func focusFixture(wm WindowManager, running bool) (*AppExecutor, *fakeRunner, *fakeTerm, Action) {
	idx := fakeIndex{"app:1": {ID: "app:1", Argv: []string{"x"}, ProcNames: []string{"x"}}}
	var procs []Proc
	if running {
		procs = []Proc{{PID: 4, Name: "x", Created: 1}, {PID: 9, Name: "y", Created: 1}}
	}
	fr, term := &fakeRunner{}, &fakeTerm{}
	x := &AppExecutor{Index: idx, Runner: fr, Procs: fakeProcs{procs}, Term: term, Windows: wm}
	return x, fr, term, Action{Item: "app:1", Kind: KindApp}
}

func TestTapOpenFocusMinimizeAndRelaunch(t *testing.T) {
	cases := []struct {
		name    string
		wm      *fakeWM
		running bool
		calls   []string
		starts  int
	}{
		{"parado abre", &fakeWM{}, false, nil, 1},
		{"atrás vem para a frente", &fakeWM{win: Window{ID: 7}, found: true}, true, []string{"activate:7"}, 0},
		{"na frente minimiza", &fakeWM{win: Window{ID: 7, Front: true}, found: true}, true, []string{"minimize:7"}, 0},
		{"sem janela abre de novo", &fakeWM{}, true, nil, 1},
	}
	for _, c := range cases {
		x, fr, term, a := focusFixture(c.wm, c.running)
		if err := x.Run(context.Background(), a, nil, false); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !reflect.DeepEqual(c.wm.calls, c.calls) || len(fr.starts) != c.starts || len(term.calls) != 0 {
			t.Fatalf("%s: janela=%v starts=%d term=%v", c.name, c.wm.calls, len(fr.starts), term.calls)
		}
		if c.running && !reflect.DeepEqual(c.wm.pids, []int{4}) {
			t.Fatalf("%s: pids=%v", c.name, c.wm.pids)
		}
	}
}

func TestTapWithoutWindowSupportNeverCloses(t *testing.T) {
	x, fr, term, a := focusFixture(nil, true)
	if err := x.Run(context.Background(), a, nil, false); !errors.Is(err, ErrNoFocus) {
		t.Fatalf("err = %v", err)
	}
	if len(fr.starts) != 0 || len(term.calls) != 0 {
		t.Fatal("não deveria abrir nem fechar")
	}
}

func TestCloseIsExplicit(t *testing.T) {
	x, fr, term, a := focusFixture(&fakeWM{}, true)
	if err := x.Close(a, false); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(term.calls, []string{"term:4"}) || len(fr.starts) != 0 {
		t.Fatalf("term=%v", term.calls)
	}
	stopped, fr2, _, a2 := focusFixture(&fakeWM{}, false)
	if err := stopped.Close(a2, false); !errors.Is(err, ErrUnavailable) || len(fr2.starts) != 0 {
		t.Fatalf("fechar app parado não pode abrir: %v", err)
	}
}

type closerExe struct {
	fakeExe
	closed []bool
	runErr error
}

func (c *closerExe) Run(context.Context, Action, *float64, bool) error { return c.runErr }
func (c *closerExe) Close(_ Action, force bool) error {
	c.closed = append(c.closed, force)
	return nil
}

func TestServiceRoutesCloseAndNoFocus(t *testing.T) {
	exe := &closerExe{runErr: ErrNoFocus}
	exe.kind = KindApp
	s := &Service{exes: map[string]Executor{KindApp: exe}}
	a := Action{ID: "a1", Kind: KindApp}
	if res := s.execute(context.Background(), a, "close", true); !res.OK {
		t.Fatalf("close: %+v", res)
	}
	if !reflect.DeepEqual(exe.closed, []bool{true}) {
		t.Fatalf("closed=%v", exe.closed)
	}
	res := s.execute(context.Background(), a, "", false)
	if res.Code != "unavailable" || res.Msg != noFocusMsg {
		t.Fatalf("sem foco: %+v", res)
	}
	s.exes[KindApp] = &exe.fakeExe
	if res := s.execute(context.Background(), a, "close", false); res.OK || res.Code != "failed" {
		t.Fatalf("executor sem Close: %+v", res)
	}
}

func TestAppStateTellsFrontFromBackground(t *testing.T) {
	cases := map[string]struct {
		wm      WindowManager
		running bool
		active  bool
		front   bool
	}{
		"parado":     {&fakeWM{}, false, false, false},
		"atrás":      {&fakeWM{found: true}, true, true, false},
		"na frente":  {&fakeWM{found: true, win: Window{Front: true}}, true, true, true},
		"sem janela": {nil, true, true, true},
	}
	for name, c := range cases {
		x, _, _, a := focusFixture(c.wm, c.running)
		st, ok := x.State(a)
		if !ok || st.Active != c.active || st.Front != c.front {
			t.Errorf("%s: %+v %v", name, st, ok)
		}
	}
}

func TestRunPushesStateWithoutWaitingForTheTick(t *testing.T) {
	exe := &fakeExe{kind: KindApp}
	reg, err := NewFileRegistry(filepath.Join(t.TempDir(), "a.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Put(Action{ID: "a1", Kind: KindApp, Device: "d1", Approved: true}); err != nil {
		t.Fatal(err)
	}
	s := NewService(reg, fakeCat{}, []Executor{exe}, NewApprovals(reg))
	s.SetClock(clock.NewFake(time.Unix(0, 0))) // o tique nunca dispara
	ctx, cancel := context.WithCancel(context.Background())
	ch := s.WatchStates(ctx, "d1")
	defer func() { cancel(); <-ch }()
	exe.state = protocol.State{Active: true}
	if res := s.Run(ctx, "d1", "a1", "", false); !res.OK {
		t.Fatalf("run: %+v", res)
	}
	select {
	case delta := <-ch:
		if !delta["a1"].Active {
			t.Fatalf("delta = %+v", delta)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("estado não foi empurrado")
	}
}
