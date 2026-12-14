package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderSystemdUnit(t *testing.T) {
	u := RenderSystemdUnit("/home/u/bin/painel-pc")
	for _, want := range []string{
		"After=graphical-session.target",
		"PartOf=graphical-session.target",
		"RestartPreventExitStatus=75",
		"SuccessExitStatus=75",
		`ExecStart="/home/u/bin/painel-pc" run`,
		"WantedBy=graphical-session.target",
		"Restart=on-failure",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("unit sem %q:\n%s", want, u)
		}
	}
	if strings.Contains(u, "ExecStartPre") || ExitAlreadyRunning != 75 {
		t.Errorf("ExecStartPre inútil voltou ou código mudou:\n%s", u)
	}
}

func TestRenderSystemdUnitQuotesSpecials(t *testing.T) {
	u := RenderSystemdUnit(`/opt/my "app"/100%/painel-pc`)
	if !strings.Contains(u, `ExecStart="/opt/my \"app\"/100%%/painel-pc" run`) {
		t.Fatalf("quoting:\n%s", u)
	}
}

func TestRenderRunKeyCommand(t *testing.T) {
	got := RenderRunKeyCommand(`C:\Users\Ana Maria\painel-pc.exe`)
	if got != `"C:\Users\Ana Maria\painel-pc.exe" run` {
		t.Fatalf("%q", got)
	}
}

func TestRunKeyConstants(t *testing.T) {
	if RunKeyPath != `Software\Microsoft\Windows\CurrentVersion\Run` || RunValueName == "" {
		t.Fatal(RunKeyPath, RunValueName)
	}
}

type fakeCtl struct{ calls [][]string }

func (f *fakeCtl) run(name string, args ...string) error {
	f.calls = append(f.calls, append([]string{name}, args...))
	return nil
}

func TestInstallSystemdWritesUnitImportsEnvAndEnables(t *testing.T) {
	dir := t.TempDir()
	ctl := &fakeCtl{}
	path, err := installSystemd(dir, "/bin/painel-pc", ctl.run)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "systemd", "user", UnitName) {
		t.Fatal(path)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), `ExecStart="/bin/painel-pc" run`) {
		t.Fatalf("%v %s", err, b)
	}
	vars := strings.Join(SessionEnvVars, " ")
	want := []string{
		"systemctl --user import-environment " + vars,
		"dbus-update-activation-environment --systemd " + vars,
		"systemctl --user daemon-reload",
		"systemctl --user enable " + UnitName,
	}
	if len(ctl.calls) != len(want) {
		t.Fatalf("%v", ctl.calls)
	}
	for i, w := range want {
		if got := strings.Join(ctl.calls[i], " "); got != w {
			t.Errorf("chamada %d: %q != %q", i, got, w)
		}
	}
}

func TestUninstallSystemdRemovesUnit(t *testing.T) {
	dir := t.TempDir()
	ctl := &fakeCtl{}
	path, _ := installSystemd(dir, "/bin/painel-pc", ctl.run)
	if err := uninstallSystemd(dir, ctl.run); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unit ainda existe")
	}
	if err := uninstallSystemd(dir, ctl.run); err != nil {
		t.Fatalf("segunda remocao deve ser idempotente: %v", err)
	}
}

func TestBuildICOIsValid(t *testing.T) {
	b, err := BuildICO()
	if err != nil || len(b) < 22 {
		t.Fatal(err, len(b))
	}
	if b[0] != 0 || b[1] != 0 || b[2] != 1 || b[3] != 0 || b[4] != 1 {
		t.Fatalf("cabecalho ICO: %v", b[:6])
	}
	if string(b[22:26]) != "\x89PNG" {
		t.Fatal("payload nao e PNG")
	}
}
