package actions

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/process"

	"painelpc/servidor/internal/protocol"
)

// AppEntry é um app instalado, resolvido para argv (nunca uma linha de shell).
type AppEntry struct {
	ID        string
	Name      string
	Argv      []string
	Env       []string
	IconName  string   // Icon= do .desktop (Linux)
	ExePath   string   // caminho absoluto resolvido (symlinks) do executável, se conhecido
	ProcNames []string // nomes de executável (sem caminho, sem .exe, minúsculos) do grupo do app
	AUMID     string   // app empacotado: abre e casa processos por aqui, sem Argv
}

// procKey normaliza um caminho ou nome de executável para comparar processos.
func procKey(exe string) string {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(exe, `\`, "/")))
	return strings.TrimSuffix(base, ".exe")
}

// Proc é um processo em execução.
type Proc struct {
	PID     int
	Name    string // nome do executável (como o SO informa)
	Exe     string // caminho, se conhecido
	Created int64  // instante de criação (ms), 0 se desconhecido; revalida PID reciclado
	AUMID   string // identidade de app empacotado (Windows), se houver
}

// ProcessLister lista os processos em execução.
type ProcessLister interface{ List() ([]Proc, error) }

// Terminator encerra um processo: gracioso (WM_CLOSE/SIGTERM) ou forçado.
type Terminator interface {
	Terminate(pid int, force bool) error
}

// AppIndex resolve itens do catálogo para apps.
type AppIndex interface {
	Lookup(item string) (AppEntry, bool)
}

// AppCatalog guarda os apps instalados (CatalogProvider real, alimentado por scan do SO).
type AppCatalog struct {
	scan func() []AppEntry
	ttl  time.Duration
	now  func() time.Time

	mu      sync.Mutex
	entries []AppEntry
	byID    map[string]AppEntry
	at      time.Time

	scanning bool

	load  func(AppEntry) []byte // lê o ícone; nil = sem ícones
	icons map[string][]byte
}

// NewAppCatalog cria o catálogo; scan é chamado de forma preguiçosa e refeito após ttl.
func NewAppCatalog(scan func() []AppEntry, ttl time.Duration) *AppCatalog {
	return &AppCatalog{scan: scan, ttl: ttl, now: time.Now}
}

// refresh (com c.mu) só bloqueia na primeira carga. Depois, devolve a lista
// atual e refaz em segundo plano: o scan leva segundos no Windows.
func (c *AppCatalog) refresh() {
	if c.byID == nil {
		c.store(c.scan())
		return
	}
	if c.now().Sub(c.at) < c.ttl || c.scanning {
		return
	}
	c.scanning = true
	go func() {
		entries := c.scan()
		c.mu.Lock()
		defer c.mu.Unlock()
		c.store(entries)
		c.scanning = false
	}()
}

func (c *AppCatalog) store(entries []AppEntry) {
	c.entries = entries
	c.byID = make(map[string]AppEntry, len(entries))
	for _, e := range entries {
		c.byID[e.ID] = e
	}
	c.at = c.now()
}

// Items implementa CatalogProvider.
func (c *AppCatalog) Items() []protocol.CatalogItem {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refresh()
	out := make([]protocol.CatalogItem, 0, len(c.entries))
	for _, e := range c.entries {
		out = append(out, protocol.CatalogItem{Item: e.ID, Label: e.Name, Kind: KindApp, Icon: "", Available: true})
	}
	return append(out, c.browserItems()...)
}

// Lookup implementa AppIndex.
func (c *AppCatalog) Lookup(item string) (AppEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refresh()
	e, ok := c.byID[item]
	return e, ok
}

// AppExecutor abre, traz para a frente e fecha apps do catálogo.
type AppExecutor struct {
	Index   AppIndex
	Runner  Runner
	Procs   ProcessLister
	Term    Terminator
	Windows WindowManager // nil: o sistema não permite mexer em janelas
	// Watch lista processos para o estado (em cache); nil = usa Procs.
	Watch ProcessLister
	// Packaged abre um app empacotado pelo AUMID (nil fora do Windows).
	Packaged func(aumid string) error
}

// Kind implementa Executor.
func (*AppExecutor) Kind() string { return KindApp }

// Run implementa Executor (toque): parado, abre; na frente, minimiza; atrás ou
// minimizado, traz para a frente; sem janela (bandeja), executa de novo para o
// app mostrar a dele. Nunca fecha.
func (x *AppExecutor) Run(_ context.Context, a Action, _ *float64, _ bool) error {
	e, procs, err := x.running(a.Item)
	if err != nil {
		return err
	}
	if len(procs) == 0 {
		return x.launch(e)
	}
	return x.toggle(e, procs)
}

func (x *AppExecutor) toggle(e AppEntry, procs []Proc) error {
	if x.Windows == nil {
		return ErrNoFocus
	}
	win, ok, err := x.Windows.Find(pidsOf(procs))
	if err != nil {
		return err
	}
	if !ok {
		return x.launch(e)
	}
	if win.Front {
		return x.Windows.Minimize(win)
	}
	return x.Windows.Activate(win)
}

func (x *AppExecutor) launch(e AppEntry) error {
	if e.AUMID == "" {
		return x.Runner.Start(e.Argv, e.Env)
	}
	if x.Packaged == nil {
		return ErrUnavailable
	}
	return x.Packaged(e.AUMID)
}

// Close implementa Closer: gracioso, ou à força se force.
func (x *AppExecutor) Close(a Action, force bool) error {
	e, procs, err := x.running(a.Item)
	if err != nil {
		return err
	}
	if len(procs) == 0 {
		return ErrUnavailable
	}
	return x.closeAll(x.stillSame(e, procs), force)
}

// running resolve o item e lista os processos do app (vazio: parado).
func (x *AppExecutor) running(item string) (AppEntry, []Proc, error) {
	e, ok := x.Index.Lookup(item)
	if !ok {
		return AppEntry{}, nil, ErrUnavailable
	}
	procs, err := x.group(e)
	return e, procs, err
}

func pidsOf(procs []Proc) []int {
	out := make([]int, len(procs))
	for i, p := range procs {
		out[i] = p.PID
	}
	return out
}

// closeAll encerra os PIDs do grupo: gracioso, ou forçado só se force. Sucesso se ao menos
// um PID foi atingido; processo que já saiu ou sem janela não conta como falha.
func (x *AppExecutor) closeAll(procs []Proc, force bool) error {
	hit := 0
	var hard error
	for _, p := range procs {
		err := x.Term.Terminate(p.PID, force)
		switch {
		case err == nil:
			hit++
		case errors.Is(err, ErrGone), errors.Is(err, ErrUnavailable):
		case hard == nil:
			hard = err
		}
	}
	if hit > 0 {
		return nil
	}
	if hard != nil {
		return hard
	}
	return ErrUnavailable
}

// stillSame revalida (PID + instante de criação) imediatamente antes de sinalizar; falha
// fechado se o instante de criação for desconhecido (0) de qualquer lado.
func (x *AppExecutor) stillSame(e AppEntry, old []Proc) []Proc {
	fresh, err := x.group(e)
	if err != nil {
		return nil
	}
	created := make(map[int]int64, len(fresh))
	for _, p := range fresh {
		created[p.PID] = p.Created
	}
	var out []Proc
	for _, p := range old {
		if c, ok := created[p.PID]; ok && c != 0 && c == p.Created {
			out = append(out, p)
		}
	}
	return out
}

// watching é o executor que lê pela listagem em cache; agir continua usando a nova.
func (x *AppExecutor) watching() *AppExecutor {
	if x.Watch == nil {
		return x
	}
	c := *x
	c.Procs = x.Watch
	return &c
}

// State implementa Executor: active = há processo do app rodando; front = ele
// está em primeiro plano. Sem controle de janelas, todo app aberto conta como à
// frente.
func (x *AppExecutor) State(a Action) (protocol.State, bool) {
	_, procs, err := x.watching().running(a.Item)
	if err != nil {
		return protocol.State{}, false
	}
	if len(procs) == 0 {
		return protocol.State{}, true
	}
	front := x.Windows == nil || x.Windows.IsFront(pidsOf(procs))
	return protocol.State{Active: true, Front: front}, true
}

// genericNames são interpretadores e shells: nunca casam processo por nome (fechar mataria todos).
var genericNames = map[string]bool{
	"sh": true, "bash": true, "dash": true, "zsh": true, "fish": true, "env": true,
	"python": true, "python3": true, "java": true, "javaw": true, "node": true, "nodejs": true,
	"electron": true, "flatpak": true, "snap": true, "gtk-launch": true, "perl": true, "ruby": true,
	"powershell": true, "pwsh": true, "cmd": true, "wscript": true, "cscript": true,
	"mshta": true, "rundll32": true, "explorer": true, "xdg-open": true, "systemd-run": true,
	"wine": true, "wine64": true, "sudo": true, "doas": true, "nohup": true, "setsid": true, "dotnet": true,
	"mono": true, "php": true, "deno": true, "bun": true, "uv": true, "wsl": true, "wslg": true,
	"nice": true, "ionice": true, "timeout": true, "xargs": true, "taskset": true, "script": true,
	"bwrap": true, "firejail": true, "xterm": true, "gnome-terminal": true, "konsole": true,
	"pythonw": true, "python2": true, "npx": true, "npm": true, "pkexec": true, "start": true,
}

// newAppEntry monta a entrada. Nomes genéricos (wrappers, shells, interpretadores) ficam sem
// ProcNames e sem ExePath: sem estado ativo e sem fechar. Senão resolve o caminho do executável.
func newAppEntry(id, name string, argv, env []string) AppEntry {
	e := AppEntry{ID: id, Name: name, Argv: argv, Env: env}
	k := procKey(argv[0])
	if genericNames[k] {
		return e
	}
	e.ProcNames = []string{k}
	e.ExePath = resolveExe(argv[0])
	return e
}

// resolveExe devolve o caminho absoluto com symlinks resolvidos, ou "" se não der.
func resolveExe(arg0 string) string {
	p := arg0
	if !filepath.IsAbs(p) {
		lp, err := exec.LookPath(p)
		if err != nil || !filepath.IsAbs(lp) {
			return ""
		}
		p = lp
	}
	return resolvePath(p)
}

func resolvePath(p string) string {
	if r, ok := resolvedPaths.Load(p); ok {
		return r.(string)
	}
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return filepath.Clean(p) // pode existir depois: não guarda
	}
	resolvedPaths.Store(p, r)
	return r
}

// resolvedPaths evita ir ao disco por processo e por botão a cada ciclo.
var resolvedPaths sync.Map

// samePath compara caminhos já resolvidos; ci = sem diferenciar caixa (Windows).
func samePath(a, b string, ci bool) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if ci {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// truncatedComm é o limite do nome (comm) do Linux.
const truncatedComm = 15

// matches decide se o processo pertence ao app. Com caminho resolvido e Exe do processo
// conhecido, exige igualdade de caminho (nunca só o basename). Sem Exe (sem permissão),
// cai para o nome, só para nomes fora da denylist.
func (e AppEntry) matches(p Proc) bool {
	if e.AUMID != "" {
		return strings.EqualFold(e.AUMID, p.AUMID)
	}
	if e.ExePath != "" && p.Exe != "" {
		ci := runtime.GOOS == "windows"
		return samePath(e.ExePath, p.Exe, ci) || samePath(e.ExePath, resolvePath(p.Exe), ci)
	}
	if p.Exe != "" && e.ExePath == "" {
		return e.matchesName(procKey(p.Exe))
	}
	return e.matchesName(p.Name)
}

func (e AppEntry) matchesName(name string) bool {
	for _, want := range e.ProcNames {
		if !genericNames[want] && nameMatches(name, want) {
			return true
		}
	}
	return false
}

func nameMatches(name, want string) bool {
	k := procKey(name)
	if k == "" {
		return false
	}
	if k == want {
		return true
	}
	return len(name) >= truncatedComm && strings.HasPrefix(want, k)
}

// ErrGone: o processo já saiu entre listar e encerrar.
var ErrGone = errors.New("processo já saiu")

// Lidos uma vez: no Windows, os.Getppid percorre todos os processos, e
// chamá-lo por processo listado consumia vários núcleos.
var selfPID, parentPID = os.Getpid(), os.Getppid()

// protectedPID: nunca sinalizar o init, o próprio servidor nem o processo pai.
func protectedPID(pid int) bool {
	return pid <= 1 || pid == selfPID || pid == parentPID
}

func (x *AppExecutor) group(e AppEntry) ([]Proc, error) {
	procs, err := x.Procs.List()
	if err != nil {
		return nil, err
	}
	var out []Proc
	for _, p := range procs {
		if !protectedPID(p.PID) && e.matches(p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// GopsutilProcs lista processos com gopsutil.
type GopsutilProcs struct{}

// List implementa ProcessLister.
func (GopsutilProcs) List() ([]Proc, error) {
	ps, err := process.Processes()
	if err != nil {
		return nil, err
	}
	out := make([]Proc, 0, len(ps))
	for _, p := range ps {
		name, _ := p.Name()
		exe, _ := p.Exe()
		ct, _ := p.CreateTime()
		out = append(out, Proc{PID: int(p.Pid), Name: name, Exe: exe, Created: ct, AUMID: aumidOf(int(p.Pid))})
	}
	return out, nil
}
