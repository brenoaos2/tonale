package actions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/protocol"
)

// Limites de validação.
const (
	maxParams     = 8
	maxKeyLen     = 32
	maxValueLen   = 512
	maxNameLen    = 64
	paramName     = "name"
	paramApp      = "app"
	paramURL      = "url"
	paramKeys     = "keys"
	paramCmd      = "cmd"
	freeItemLabel = "Comando livre"
)

var freeKinds = map[string]bool{KindURL: true, KindHotkey: true, KindExec: true}

// Service implementa transport.ActionService.
type Service struct {
	reg     Registry
	cat     CatalogProvider
	exes    map[string]Executor
	appr    *Approvals
	mu      sync.Mutex // serializa Create (limite de pendências)
	newID   func() string
	now     func() time.Time
	watch   watcher
	icons   func(item string) []byte // nil = sem ícones
	sites   func(url string) []byte  // nil = sem favicon
	refresh func()                   // descarta caches após uma ação
	presets *Presets                 // atalhos salvos no PC; nil = nenhum
}

// NewService monta o serviço. O interruptor de comando livre fica em approvals.
func NewService(reg Registry, cat CatalogProvider, exes []Executor, approvals *Approvals) *Service {
	m := make(map[string]Executor, len(exes))
	for _, e := range exes {
		m[e.Kind()] = e
	}
	s := &Service{reg: reg, cat: cat, exes: m, appr: approvals, newID: randomID, now: time.Now}
	s.watch.clk = clock.Real{}
	return s
}

// OnApprovalChange registra o callback que o transporte usa para empurrar
// approved/rejected/states quando o admin decide.
func (s *Service) OnApprovalChange(f func(id string)) { s.appr.OnChange(f) }

// Owner devolve o aparelho dono da ação.
func (s *Service) Owner(id string) (string, bool) {
	a, ok := s.reg.Get(id)
	return a.Device, ok
}

// Approvals expõe o controle de aprovações (página de admin).
func (s *Service) Approvals() *Approvals { return s.appr }

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Service) allItems() []protocol.CatalogItem {
	items := s.presetItems()
	for _, it := range s.cat.Items() {
		if !freeKinds[it.Kind] && !freeKinds[it.Item] { // provider não sombreia url/hotkey/exec
			items = append(items, it)
		}
	}
	items = append(items,
		protocol.CatalogItem{Item: KindURL, Label: "Abrir endereço (URL)", Kind: KindURL, Icon: "link", Available: true},
		protocol.CatalogItem{Item: KindHotkey, Label: "Atalho de teclado", Kind: KindHotkey, Icon: "keyboard", Available: true},
	)
	if s.appr.AllowFree() {
		items = append(items, protocol.CatalogItem{Item: KindExec, Label: freeItemLabel, Kind: KindExec, Icon: "terminal", Available: true})
	}
	return items
}

// Catalog lista o catálogo com busca sem acento/caixa e paginação.
func (s *Service) Catalog(q string, offset, limit int) ([]protocol.CatalogItem, int) {
	return searchCatalog(s.allItems(), q, offset, limit)
}

func (s *Service) lookup(item string) (protocol.CatalogItem, bool) {
	for _, it := range s.allItems() {
		if it.Item == item {
			return it, true
		}
	}
	return protocol.CatalogItem{}, false
}

// Create cria uma ação. pending=true se depende de aprovação no PC.
func (s *Service) Create(deviceID, item string, params map[string]string) (string, bool, error) {
	if err := validateParams(params); err != nil {
		return "", false, err
	}
	if p, ok := s.presets.find(item); ok {
		return s.createPreset(deviceID, p, params)
	}
	it, ok := s.lookup(item)
	if !ok {
		return "", false, ErrNotAllowed
	}
	if err := s.checkKind(it, params); err != nil {
		return "", false, err
	}
	a := Action{ID: s.newID(), Kind: it.Kind, Item: it.Item, Device: deviceID, Params: cloneParams(params), Approved: catalogKinds[it.Kind]}
	return s.store(a)
}

func (s *Service) store(a Action) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gc(a.Device)
	mine := s.ofDevice(a.Device)
	if len(mine) >= MaxActionsPerDevice {
		return "", false, ErrActionLimit
	}
	if !a.Approved && pendingIn(mine) >= MaxPendingPerDevice {
		return "", false, ErrPendingLimit
	}
	if err := s.reg.Put(a); err != nil {
		return "", false, err
	}
	return a.ID, !a.Approved, nil
}

func (s *Service) ofDevice(device string) []Action {
	var out []Action
	for _, x := range s.reg.All() {
		if x.Device == device {
			out = append(out, x)
		}
	}
	return out
}

func pendingIn(list []Action) int {
	n := 0
	for _, x := range list {
		if !x.Approved && !x.Rejected {
			n++
		}
	}
	return n
}

func (s *Service) pendingCount(device string) int { return pendingIn(s.ofDevice(device)) }

// gc descarta ações rejeitadas antigas do aparelho; se ainda estiver no teto,
// descarta todas as rejeitadas.
func (s *Service) gc(device string) {
	mine := s.ofDevice(device)
	cutoff := s.now().Add(-RejectedTTL).Unix()
	full := len(mine) >= MaxActionsPerDevice
	for _, x := range mine {
		if x.Rejected && (full || x.DecidedAt <= cutoff) {
			_ = s.reg.Delete(x.ID)
		}
	}
}

// checkKind valida os parâmetros exigidos por tipo.
func (s *Service) checkKind(it protocol.CatalogItem, p map[string]string) error {
	switch it.Kind {
	case KindAppVolume:
		return s.checkAppRef(p[paramApp])
	case KindURL:
		return s.checkURL(p)
	case KindPower:
		return nil // ainda depende da aprovação no PC
	case KindHotkey:
		_, err := ParseHotkey(p[paramKeys])
		return err
	case KindExec:
		_, err := ParseExecArgv(p[paramCmd])
		return err
	}
	if !catalogKinds[it.Kind] {
		return ErrNotAllowed
	}
	return nil
}

// checkURL valida o endereço e, se escolhido, o navegador do catálogo.
func (s *Service) checkURL(p map[string]string) error {
	if b := p[paramBrowser]; b != "" {
		if it, ok := s.lookup(browserPrefix + b); !ok || it.Kind != KindBrowser {
			return ErrInvalid
		}
	}
	_, err := ValidateURL(p[paramURL])
	return err
}

// checkAppRef garante que appvolume aponte para um ID de app do catálogo, nunca texto livre.
func (s *Service) checkAppRef(ref string) error {
	it, ok := s.lookup(ref)
	if !ok || it.Kind != KindApp {
		return ErrInvalid
	}
	return nil
}

func validateParams(p map[string]string) error {
	if len(p) > maxParams {
		return ErrInvalid
	}
	for k, v := range p {
		if !validKey(k) || !validText(v, maxValueLen) {
			return ErrInvalid
		}
	}
	if n, ok := p[paramName]; ok && !validText(n, maxNameLen) {
		return ErrInvalid
	}
	return nil
}

func validKey(k string) bool {
	if k == "" || len(k) > maxKeyLen {
		return false
	}
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

// validText: UTF-8 válido, sem controles, até max runas.
func validText(v string, max int) bool {
	if !utf8.ValidString(v) || utf8.RuneCountInString(v) > max {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) || r == unicode.ReplacementChar || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}

func runErr(id, code, msg string) protocol.RunRes {
	return protocol.RunRes{T: "runres", ID: id, Code: code, Msg: msg}
}

// Run executa a ação, aplicando as regras de aprovação.
func (s *Service) Run(ctx context.Context, deviceID, id, arg string, force bool) protocol.RunRes {
	a, ok := s.reg.Get(id)
	if !ok || a.Rejected || a.Device != deviceID {
		return runErr(id, protocol.RunDenied, "ação não permitida")
	}
	if !a.Approved {
		return runErr(id, protocol.RunPending, "aguardando aprovação no PC")
	}
	if why := s.blocked(a); why != "" {
		return runErr(id, protocol.RunDenied, why)
	}
	res := s.execute(ctx, a, arg, force)
	if res.OK {
		s.pokeWatchers()
	}
	return res
}

func (s *Service) execute(ctx context.Context, a Action, arg string, force bool) protocol.RunRes {
	exe, ok := s.exes[a.Kind]
	if !ok {
		return runErr(a.ID, protocol.RunUnavailable, "sem executor para esta ação")
	}
	if arg == argClose {
		return closeResult(exe, a, force)
	}
	val, err := parseArg(arg)
	if err != nil {
		return runErr(a.ID, protocol.RunFailed, "argumento inválido")
	}
	return runResult(a.ID, exe.Run(ctx, a, val, force))
}

func closeResult(exe Executor, a Action, force bool) protocol.RunRes {
	c, ok := exe.(Closer)
	if !ok {
		return runErr(a.ID, protocol.RunFailed, "argumento inválido")
	}
	return runResult(a.ID, c.Close(a, force))
}

func runResult(id string, err error) protocol.RunRes {
	switch {
	case err == nil:
		return protocol.RunRes{T: "runres", ID: id, OK: true}
	case errors.Is(err, ErrNoFocus):
		return runErr(id, protocol.RunUnavailable, noFocusMsg)
	case errors.Is(err, ErrUnavailable):
		return runErr(id, protocol.RunUnavailable, "indisponível neste momento")
	}
	return runErr(id, protocol.RunFailed, "falha ao executar")
}

func parseArg(arg string) (*float64, error) {
	if arg == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(arg, 64)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// States devolve o estado das ações do aparelho (nunca as de outros).
func (s *Service) States(deviceID string) map[string]protocol.State {
	out := map[string]protocol.State{}
	for _, a := range s.ofDevice(deviceID) {
		out[a.ID] = s.stateOf(a)
	}
	return out
}

// StateOf devolve o estado de uma ação (para deltas após decisão do admin).
func (s *Service) StateOf(id string) (protocol.State, bool) {
	a, ok := s.reg.Get(id)
	if !ok {
		return protocol.State{}, false
	}
	return s.stateOf(a), true
}

func (s *Service) stateOf(a Action) protocol.State {
	st := protocol.State{Approval: a.Approval()}
	if !a.Approved {
		return st
	}
	exe, ok := s.exes[a.Kind]
	if !ok || s.blocked(a) != "" {
		st.Unavailable = true
		return st
	}
	es, ok := exe.State(a)
	if !ok {
		st.Unavailable = true
		return st
	}
	es.Approval = st.Approval
	return es
}
