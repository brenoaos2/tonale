package actions

import (
	"context"
	"testing"
)

type fakeTabs struct{ open string }

func (f fakeTabs) FocusTab(_ context.Context, url string) (string, bool) {
	return "Título", url == f.open
}

func TestURLButtonFocusesOpenTabInsteadOfOpening(t *testing.T) {
	runner := &presetRunner{}
	raised := ""
	x := URLExecutor{Runner: runner, GOOS: "windows", Tabs: fakeTabs{open: "https://a.com"}, Raise: func(s string) { raised = s }}
	run := func(u string) {
		t.Helper()
		if err := x.Run(context.Background(), Action{Params: map[string]string{paramURL: u}}, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	run("https://a.com")
	if runner.argv != nil || raised != "Título" {
		t.Fatal(runner.argv, raised)
	}
	run("https://b.com")
	if runner.argv == nil {
		t.Fatal("sem a aba, abre como antes")
	}
}
