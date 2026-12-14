package actions

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
)

type startCall struct{ argv, env []string }

type fakeRunner struct {
	starts []startCall
	runs   [][]string
	ctxDL  bool
	err    error
}

func (f *fakeRunner) Start(argv, env []string) error {
	f.starts = append(f.starts, startCall{argv, env})
	return f.err
}

func (f *fakeRunner) Run(ctx context.Context, argv []string) error {
	_, f.ctxDL = ctx.Deadline()
	f.runs = append(f.runs, argv)
	return f.err
}

type fakeProcs struct{ list []Proc }

func (f fakeProcs) List() ([]Proc, error) { return f.list, nil }

type fakeTerm struct{ calls []string }

func (f *fakeTerm) Terminate(pid int, force bool) error {
	k := "term"
	if force {
		k = "kill"
	}
	f.calls = append(f.calls, k+":"+itoa(pid))
	return nil
}

func itoa(n int) string { return strconv.Itoa(n) }

type fakeIndex map[string]AppEntry

func (f fakeIndex) Lookup(i string) (AppEntry, bool) { e, ok := f[i]; return e, ok }

func assertNoShell(t *testing.T, argv []string) {
	t.Helper()
	switch procKey(argv[0]) {
	case "sh", "bash", "cmd", "powershell", "zsh", "start", "explorer":
		t.Fatalf("shell no argv[0]: %v", argv)
	}
}

func TestOpenResolvesDesktopEntryNoShellInjection(t *testing.T) {
	dir := t.TempDir()
	desktop := "[Desktop Entry]\nType=Application\nName=Evil; rm -rf /\nExec=env FOO=bar /opt/app/run \"a & b\" 'q' ; | % \"x\\\"y\" %U --f=%f\n"
	if err := os.WriteFile(filepath.Join(dir, "evil.desktop"), []byte(desktop), 0o600); err != nil {
		t.Fatal(err)
	}
	cat := NewAppCatalog(func() []AppEntry { return scanDesktopDirs([]string{dir}) }, time.Hour)
	items := cat.Items()
	if len(items) != 1 || items[0].Label != "Evil; rm -rf /" {
		t.Fatalf("items = %+v", items)
	}
	fr := &fakeRunner{}
	x := &AppExecutor{Index: cat, Runner: fr, Procs: fakeProcs{}, Term: &fakeTerm{}}
	if err := x.Run(context.Background(), Action{Item: items[0].Item}, nil, false); err != nil {
		t.Fatal(err)
	}
	want := []string{"/opt/app/run", "a & b", "'q'", ";", "|", "%", "x\"y", "--f="}
	got := fr.starts[0]
	if !reflect.DeepEqual(got.argv, want) {
		t.Fatalf("argv = %q, want %q", got.argv, want)
	}
	if !reflect.DeepEqual(got.env, []string{"FOO=bar"}) {
		t.Fatalf("env = %q", got.env)
	}
	assertNoShell(t, got.argv)
}

func TestParseDesktopExecFieldCodes(t *testing.T) {
	cases := map[string][]string{
		`firefox %u`:                {"firefox"},
		`app %F %i --x 100%%`:       {"app", "--x", "100%"},
		`"/opt/My App/bin" -a "%f"`: {"/opt/My App/bin", "-a"},
	}
	for in, want := range cases {
		got, _ := parseDesktopExec(in)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestAppActiveStateFromProcessList(t *testing.T) {
	idx := fakeIndex{"app:1": {ID: "app:1", ProcNames: []string{"firefox"}}}
	a := Action{Item: "app:1"}
	x := &AppExecutor{Index: idx, Runner: &fakeRunner{}, Term: &fakeTerm{}}
	x.Procs = fakeProcs{[]Proc{{Created: 1, PID: 1, Name: "bash"}}}
	if st, ok := x.State(a); !ok || st.Active {
		t.Fatalf("parado: %+v %v", st, ok)
	}
	x.Procs = fakeProcs{[]Proc{{Created: 1, PID: 1, Name: "bash"}, {Created: 1, PID: 2, Name: "Firefox.exe"}}}
	if st, ok := x.State(a); !ok || !st.Active {
		t.Fatalf("rodando: %+v %v", st, ok)
	}
	if _, ok := x.State(Action{Item: "app:zzz"}); ok {
		t.Fatal("item desconhecido deveria ser indisponível")
	}
}

func TestCloseGracefulThenForceOnlyWhenRequested(t *testing.T) {
	idx := fakeIndex{"app:1": {ID: "app:1", Argv: []string{"x"}, ProcNames: []string{"x"}}}
	procs := fakeProcs{[]Proc{{Created: 1, PID: 4, Exe: "/usr/bin/x"}, {Created: 1, PID: 5, Name: "x"}, {Created: 1, PID: 6, Name: "y"}}}
	for _, force := range []bool{false, true} {
		term := &fakeTerm{}
		fr := &fakeRunner{}
		x := &AppExecutor{Index: idx, Runner: fr, Procs: procs, Term: term}
		if err := x.Close(Action{Item: "app:1"}, force); err != nil {
			t.Fatal(err)
		}
		want := []string{"term:4", "term:5"}
		if force {
			want = []string{"kill:4", "kill:5"}
		}
		if !reflect.DeepEqual(term.calls, want) {
			t.Fatalf("force=%v calls=%v want %v", force, term.calls, want)
		}
		if len(fr.starts) != 0 {
			t.Fatal("não deveria abrir com o app rodando")
		}
	}
}

func TestURLOnlyHttpHttps(t *testing.T) {
	bad := []string{"", "file:///etc/passwd", "javascript:alert(1)", "http://", "https:///x", "ftp://a.b", "//a.b", "example.com", " http://a.b", "data:text/html,x"}
	for _, u := range bad {
		if _, err := ValidateURL(u); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q deveria ser rejeitada", u)
		}
	}
	u := "https://exemplo.com/a?x=1&y=2;z|w%20\"'"
	if _, err := ValidateURL(u); err != nil {
		t.Fatal(err)
	}
	for goos, want := range map[string][]string{
		"linux":   {"xdg-open", u},
		"windows": {"rundll32", "url.dll,FileProtocolHandler", u},
	} {
		fr := &fakeRunner{}
		if err := (URLExecutor{Runner: fr, GOOS: goos}).Run(context.Background(), Action{Params: map[string]string{paramURL: u}}, nil, false); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(fr.starts[0].argv, want) {
			t.Fatalf("%s argv = %q", goos, fr.starts[0].argv)
		}
	}
	fr := &fakeRunner{}
	if err := (URLExecutor{Runner: fr}).Run(context.Background(), Action{Params: map[string]string{paramURL: "file:///x"}}, nil, false); err == nil || len(fr.starts) != 0 {
		t.Fatal("file: não pode executar")
	}
}

func TestExecArgvNoShellWithTimeout(t *testing.T) {
	fr := &fakeRunner{}
	x := ExecExecutor{Runner: fr}
	a := Action{Params: map[string]string{paramCmd: `["/bin/echo","a & b","; rm -rf /","$(x)","%PATH%"]`}}
	if err := x.Run(context.Background(), a, nil, false); err != nil {
		t.Fatal(err)
	}
	if !fr.ctxDL {
		t.Fatal("sem timeout")
	}
	want := []string{"/bin/echo", "a & b", "; rm -rf /", "$(x)", "%PATH%"}
	if !reflect.DeepEqual(fr.runs[0], want) {
		t.Fatalf("argv = %q", fr.runs[0])
	}
	assertNoShell(t, fr.runs[0])
	for _, bad := range []string{"", "ls -la", `[]`, `[""]`, `"ls"`, `["a\u0000b"]`} {
		if err := x.Run(context.Background(), Action{Params: map[string]string{paramCmd: bad}}, nil, false); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q deveria ser inválido", bad)
		}
	}
	if got := DescribeExec(a); !strings.HasPrefix(got, `"/bin/echo" "a & b"`) {
		t.Fatalf("describe = %s", got)
	}
}

func TestExecDeniedWhenFreeOffThroughService(t *testing.T) {
	r := newRig(t, baseCat())
	fr := &fakeRunner{}
	appr := r.svc.Approvals()
	svc := NewService(r.reg, baseCat(), []Executor{ExecExecutor{Runner: fr}}, appr)
	appr.SetAllowFree(true)
	id, pending, err := svc.Create("d1", KindExec, map[string]string{paramCmd: `["/bin/true"]`})
	if err != nil || !pending {
		t.Fatalf("create: %v %v", err, pending)
	}
	if err := appr.Approve(id); err != nil {
		t.Fatal(err)
	}
	appr.SetAllowFree(false)
	if res := svc.Run(context.Background(), "d1", id, "", false); res.OK || len(fr.runs) != 0 {
		t.Fatalf("deveria negar: %+v", res)
	}
	appr.SetAllowFree(true)
	if res := svc.Run(context.Background(), "d1", id, "", false); !res.OK || len(fr.runs) != 1 {
		t.Fatalf("deveria rodar: %+v", res)
	}
}

type fakeMedia struct {
	sent  []MediaCmd
	avail bool
}

func (f *fakeMedia) Send(c MediaCmd) error { f.sent = append(f.sent, c); return nil }
func (f *fakeMedia) Available() bool       { return f.avail }

func TestMediaExecutorMapsItems(t *testing.T) {
	fm := &fakeMedia{avail: true}
	x := MediaExecutor{Backend: fm}
	for item, want := range mediaItems {
		if err := x.Run(context.Background(), Action{Item: item}, nil, false); err != nil {
			t.Fatal(err)
		}
		if fm.sent[len(fm.sent)-1] != want {
			t.Fatalf("%s -> %v", item, fm.sent)
		}
	}
	if err := x.Run(context.Background(), Action{Item: "media:x"}, nil, false); !errors.Is(err, ErrUnavailable) {
		t.Fatal("item inválido")
	}
	if _, ok := x.State(Action{Item: ItemMediaNext}); !ok {
		t.Fatal("disponível")
	}
	fm.avail = false
	if _, ok := x.State(Action{Item: ItemMediaNext}); ok {
		t.Fatal("indisponível sem player")
	}
	if n := len((MediaCatalog{}).Items()); n != 3 {
		t.Fatalf("itens = %d", n)
	}
}

func TestPickPlayerPrefersPlaying(t *testing.T) {
	st := map[string]string{"b": "Paused", "c": "Playing", "a": "Paused"}
	f := func(n string) string { return st[n] }
	if n, _ := pickPlayer([]string{"b", "c", "a"}, f); n != "c" {
		t.Fatalf("got %s", n)
	}
	delete(st, "c")
	if n, _ := pickPlayer([]string{"b", "a"}, f); n != "a" {
		t.Fatalf("got %s", n)
	}
	if _, ok := pickPlayer(nil, f); ok {
		t.Fatal("sem players")
	}
}

// buildLnk monta um .lnk mínimo: cabeçalho, LinkInfo com caminho local e StringData unicode (args).
func buildLnk(target, args string) []byte {
	h := make([]byte, lnkHeaderSize)
	binary.LittleEndian.PutUint32(h, lnkHeaderSize)
	flags := uint32(lnkFlagLinkInfo | lnkFlagUnicode)
	if args != "" {
		flags |= lnkFlagArgs
	}
	binary.LittleEndian.PutUint32(h[0x14:], flags)
	base := append([]byte(target), 0)
	suffix := []byte{0}
	li := make([]byte, 28)
	binary.LittleEndian.PutUint32(li[0:], uint32(28+len(base)+len(suffix)))
	binary.LittleEndian.PutUint32(li[4:], 28)
	binary.LittleEndian.PutUint32(li[8:], 1)
	binary.LittleEndian.PutUint32(li[16:], 28)
	binary.LittleEndian.PutUint32(li[24:], uint32(28+len(base)))
	out := append(append(h, li...), base...)
	out = append(out, suffix...)
	if args != "" {
		u := utf16.Encode([]rune(args))
		n := make([]byte, 2+2*len(u))
		binary.LittleEndian.PutUint16(n, uint16(len(u)))
		for i, c := range u {
			binary.LittleEndian.PutUint16(n[2+2*i:], c)
		}
		out = append(out, n...)
	}
	return out
}

func TestLnkResolvesToExeArgvNoShell(t *testing.T) {
	data := buildLnk(`C:\Program Files\App\app.exe`, `--a "b & c" ; %x%`)
	argv, err := lnkToArgv(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`C:\Program Files\App\app.exe`, "--a", "b & c", ";", "%x%"}
	if !reflect.DeepEqual(argv, want) {
		t.Fatalf("argv = %q", argv)
	}
	if _, err := lnkToArgv(buildLnk(`C:\x\run.bat`, "")); err == nil {
		t.Fatal(".bat deve ser rejeitado")
	}
	if _, err := lnkToArgv([]byte("lixo")); err == nil {
		t.Fatal("lixo deve falhar")
	}
	if _, err := lnkToArgv(data[:60]); err == nil {
		t.Fatal("truncado deve falhar")
	}
}

// Vencido o prazo, a lista atual segue respondendo enquanto o scan (lento no
// Windows) roda em segundo plano.
func TestAppCatalogCachesAndSearches(t *testing.T) {
	var n atomic.Int32
	release := make(chan struct{})
	now := time.Unix(0, 0)
	c := NewAppCatalog(func() []AppEntry {
		if n.Add(1) > 1 {
			<-release
		}
		return []AppEntry{{ID: "app:1", Name: "Calculadora"}}
	}, time.Minute)
	c.now = func() time.Time { return now }
	c.Items()
	c.Lookup("app:1")
	if n.Load() != 1 {
		t.Fatalf("scans = %d", n.Load())
	}
	now = now.Add(2 * time.Minute)
	for range 3 { // não bloqueia nem dispara scans repetidos
		if _, ok := c.Lookup("app:1"); !ok {
			t.Fatal("deveria responder com a lista atual")
		}
	}
	close(release)
	for range 100 {
		c.mu.Lock()
		done := !c.scanning
		c.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n.Load() != 2 {
		t.Fatalf("scans = %d", n.Load())
	}
	got := CombineCatalogs{c, MediaCatalog{}}.Items()
	if len(got) != 4 || got[0].Kind != KindApp {
		t.Fatalf("items = %+v", got)
	}
}

type errTerm struct{ errs map[int]error }

func (f errTerm) Terminate(pid int, _ bool) error { return f.errs[pid] }

func TestClosePartialErrors(t *testing.T) {
	idx := fakeIndex{"a": {ID: "a", ProcNames: []string{"x"}}}
	procs := fakeProcs{[]Proc{{Created: 1, PID: 10, Name: "x"}, {Created: 1, PID: 11, Name: "x"}, {Created: 1, PID: 12, Name: "x"}}}
	run := func(errs map[int]error) error {
		x := &AppExecutor{Index: idx, Runner: &fakeRunner{}, Procs: procs, Term: errTerm{errs}}
		return x.Close(Action{Item: "a"}, false)
	}
	if err := run(map[int]error{11: ErrUnavailable, 12: ErrGone}); err != nil {
		t.Fatalf("um atingido deve ser sucesso: %v", err)
	}
	if err := run(map[int]error{10: ErrUnavailable, 11: ErrGone, 12: ErrUnavailable}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nenhum atingido: %v", err)
	}
	boom := errors.New("boom")
	if err := run(map[int]error{10: boom, 11: ErrGone, 12: ErrGone}); !errors.Is(err, boom) {
		t.Fatalf("erro real: %v", err)
	}
}

func TestGenericLaunchersNeverMatchProcesses(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"a.desktop": "[Desktop Entry]\nType=Application\nName=A\nExec=sh -c \"foo\"\n",
		"b.desktop": "[Desktop Entry]\nType=Application\nName=B\nExec=/usr/bin/python3 /opt/x.py\n",
		"c.desktop": "[Desktop Entry]\nType=Application\nName=C\nExec=env X=1 flatpak run org.x.App\n",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries := scanDesktopDirs([]string{dir})
	if len(entries) != 3 {
		t.Fatalf("entries = %d", len(entries))
	}
	term := &fakeTerm{}
	procs := fakeProcs{[]Proc{{Created: 1, PID: 100, Name: "sh"}, {Created: 1, PID: 101, Name: "python3", Exe: "/usr/bin/python3"}, {Created: 1, PID: 102, Name: "flatpak"}}}
	for _, e := range entries {
		fr := &fakeRunner{}
		x := &AppExecutor{Index: fakeIndex{e.ID: e}, Runner: fr, Procs: procs, Term: term}
		if st, _ := x.State(Action{Item: e.ID}); st.Active {
			t.Fatalf("%s não pode ficar ativo", e.Name)
		}
		if err := x.Run(context.Background(), Action{Item: e.ID}, nil, true); err != nil || len(fr.starts) != 1 {
			t.Fatalf("%s deve abrir: %v", e.Name, err)
		}
	}
	if len(term.calls) != 0 {
		t.Fatalf("nada pode ser encerrado: %v", term.calls)
	}
	// .lnk para powershell.exe
	argv, err := lnkToArgv(buildLnk(`C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, "-File x.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	if e := newAppEntry("l", "PS", argv, nil); len(e.ProcNames) != 0 {
		t.Fatalf("powershell genérico: %v", e.ProcNames)
	}
}

func TestNeverSignalsOwnOrInitPID(t *testing.T) {
	idx := fakeIndex{"a": {ID: "a", ProcNames: []string{"x"}}}
	procs := fakeProcs{[]Proc{{Created: 1, PID: 1, Name: "x"}, {Created: 1, PID: os.Getpid(), Name: "x"}, {Created: 1, PID: os.Getppid(), Name: "x"}, {Created: 1, PID: 0, Name: "x"}}}
	term := &fakeTerm{}
	x := &AppExecutor{Index: idx, Runner: &fakeRunner{}, Procs: procs, Term: term}
	if st, _ := x.State(Action{Item: "a"}); st.Active {
		t.Fatal("PIDs protegidos não contam")
	}
	_ = x.Close(Action{Item: "a"}, true)
	if len(term.calls) != 0 {
		t.Fatalf("calls = %v", term.calls)
	}
}

type seqProcs struct {
	lists [][]Proc
	n     int
}

func (s *seqProcs) List() ([]Proc, error) {
	l := s.lists[min(s.n, len(s.lists)-1)]
	s.n++
	return l, nil
}

func TestForceRevalidatesCreationTime(t *testing.T) {
	idx := fakeIndex{"a": {ID: "a", ProcNames: []string{"x"}}}
	procs := &seqProcs{lists: [][]Proc{
		{{PID: 50, Name: "x", Created: 1}, {PID: 51, Name: "x", Created: 2}},
		{{PID: 50, Name: "x", Created: 999}, {PID: 51, Name: "x", Created: 2}}, // 50 reciclado
	}}
	term := &fakeTerm{}
	x := &AppExecutor{Index: idx, Runner: &fakeRunner{}, Procs: procs, Term: term}
	if err := x.Close(Action{Item: "a"}, true); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(term.calls, []string{"kill:51"}) {
		t.Fatalf("calls = %v", term.calls)
	}
}

func TestTruncatedLinuxCommMatches(t *testing.T) {
	e := AppEntry{ProcNames: []string{"gnome-calculator"}}
	if !e.matches(Proc{Name: "gnome-calculato"}) {
		t.Fatal("comm truncado deveria casar")
	}
	if e.matches(Proc{Name: "gnome-term"}) {
		t.Fatal("prefixo curto não casa")
	}
}

func TestLnkHostileInputs(t *testing.T) {
	good := buildLnk(`C:\a\b.exe`, "")
	// ramo IDList: flag ligada com tamanho além do arquivo
	idl := append([]byte{}, good...)
	binary.LittleEndian.PutUint32(idl[0x14:], lnkFlagIDList|lnkFlagLinkInfo)
	idl = append(idl, 0xFF, 0xFF)
	// LinkInfo com offsets e size absurdos
	off := append([]byte{}, good...)
	binary.LittleEndian.PutUint32(off[lnkHeaderSize+16:], 0xFFFFFFF0)
	sz := append([]byte{}, good...)
	binary.LittleEndian.PutUint32(sz[lnkHeaderSize:], 0)
	big := append([]byte{}, good...)
	binary.LittleEndian.PutUint32(big[lnkHeaderSize:], 0x7FFFFFFF)
	trunc := buildLnk(`C:\a\b.exe`, "abcdef")
	trunc = trunc[:len(trunc)-5]
	for i, d := range [][]byte{idl, off, sz, big, trunc} {
		if _, err := parseLnk(d); err == nil {
			t.Errorf("caso %d deveria falhar", i)
		}
	}
}

func mkExe(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestMatchRequiresResolvedPathEquality(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "opt", "x", "server")
	other := filepath.Join(dir, "usr", "bin", "server")
	link := filepath.Join(dir, "bin", "srv")
	mkExe(t, real)
	mkExe(t, other)
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	e := newAppEntry("a", "S", []string{real}, nil)
	if e.ExePath == "" {
		t.Fatal("caminho deveria resolver")
	}
	if !e.matches(Proc{Created: 1, PID: 5, Name: "server", Exe: real}) {
		t.Fatal("mesmo caminho casa")
	}
	if !e.matches(Proc{Created: 1, PID: 5, Name: "srv", Exe: link}) {
		t.Fatal("symlink resolvido casa")
	}
	if e.matches(Proc{Created: 1, PID: 6, Name: "server", Exe: other}) {
		t.Fatal("mesmo basename com outro caminho NÃO casa")
	}
	term := &fakeTerm{}
	x := &AppExecutor{Index: fakeIndex{"a": e}, Runner: &fakeRunner{}, Term: term,
		Procs: fakeProcs{[]Proc{{Created: 1, PID: 6, Name: "server", Exe: other}}}}
	if st, _ := x.State(Action{Item: "a"}); st.Active {
		t.Fatal("não pode ficar ativo")
	}
	_ = x.Close(Action{Item: "a"}, true)
	if len(term.calls) != 0 {
		t.Fatalf("kill indevido: %v", term.calls)
	}
	// Exe vazio: cai para o nome.
	if !e.matches(Proc{Created: 1, PID: 7, Name: "server"}) {
		t.Fatal("sem Exe, nome casa")
	}
	// caixa só importa no Windows
	if !samePath(`C:\A\B.EXE`, `c:\a\b.exe`, true) || samePath("/a/B", "/a/b", false) {
		t.Fatal("samePath")
	}
}

func TestNewWrappersNeverMatchByName(t *testing.T) {
	for _, w := range []string{"wine", "sudo", "nohup", "setsid", "dotnet", "mono", "php", "deno", "bun", "uv", "wsl"} {
		e := newAppEntry("w", "W", []string{"/usr/bin/" + w, "app"}, nil)
		if len(e.ProcNames) != 0 || e.ExePath != "" {
			t.Errorf("%s deveria ser genérico", w)
		}
		if e.matches(Proc{Created: 1, PID: 9, Name: w}) || e.matches(Proc{Created: 1, PID: 9, Name: w, Exe: "/usr/bin/" + w}) {
			t.Errorf("%s não pode casar", w)
		}
	}
}

func TestStillSameFailsClosedOnZeroCreated(t *testing.T) {
	idx := fakeIndex{"a": {ID: "a", ProcNames: []string{"x"}}}
	for _, force := range []bool{false, true} {
		term := &fakeTerm{}
		x := &AppExecutor{Index: idx, Runner: &fakeRunner{}, Term: term, Procs: fakeProcs{[]Proc{{PID: 30, Name: "x"}}}}
		_ = x.Close(Action{Item: "a"}, force)
		if len(term.calls) != 0 {
			t.Fatalf("force=%v: Created 0 deve falhar fechado: %v", force, term.calls)
		}
	}
}
