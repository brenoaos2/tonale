package actions

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"painelpc/servidor/internal/protocol"
	"painelpc/servidor/internal/transport"
)

var _ transport.ActionService = (*Service)(nil)

type fakeCat struct{ items []protocol.CatalogItem }

func (f fakeCat) Items() []protocol.CatalogItem { return f.items }

type fakeExe struct {
	kind  string
	runs  atomic.Int32
	err   error
	state protocol.State
}

func (f *fakeExe) Kind() string { return f.kind }
func (f *fakeExe) Run(context.Context, Action, *float64, bool) error {
	f.runs.Add(1)
	return f.err
}
func (f *fakeExe) State(Action) (protocol.State, bool) { return f.state, true }

func baseCat() fakeCat {
	return fakeCat{items: []protocol.CatalogItem{
		{Item: "app:fx", Label: "Firefox", Kind: KindApp, Available: true},
		{Item: "volume", Label: "Volume", Kind: KindVolume, Available: true},
	}}
}

type rig struct {
	svc  *Service
	reg  *FileRegistry
	exes map[string]*fakeExe
	path string
}

func newRig(t *testing.T, cat CatalogProvider) *rig {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sub", "actions.json")
	return rigAt(t, path, cat)
}

func rigAt(t *testing.T, path string, cat CatalogProvider) *rig {
	t.Helper()
	reg, err := NewFileRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{reg: reg, exes: map[string]*fakeExe{}, path: path}
	var exes []Executor
	for _, k := range []string{KindApp, KindVolume, KindURL, KindHotkey, KindExec, KindAppVolume} {
		e := &fakeExe{kind: k}
		r.exes[k] = e
		exes = append(exes, e)
	}
	r.svc = NewService(reg, cat, exes, NewApprovals(reg))
	return r
}

func TestCatalogItemApprovedImmediately(t *testing.T) {
	r := newRig(t, baseCat())
	id, pending, err := r.svc.Create("d1", "app:fx", nil)
	if err != nil || pending || id == "" {
		t.Fatalf("id=%q pending=%v err=%v", id, pending, err)
	}
	if res := r.svc.Run(context.Background(), "d1", id, "", false); !res.OK {
		t.Fatalf("run: %+v", res)
	}
}

func TestDeckListsOnlyApprovedOnce(t *testing.T) {
	r := newRig(t, baseCat())
	r.svc.Create("d1", "app:fx", nil)
	r.svc.Create("d2", "app:fx", nil)
	r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"}) // pendente
	got := r.svc.Deck()
	if len(got) != 1 || got[0].Label != "Firefox" {
		t.Fatalf("deck = %+v", got)
	}
}

func TestAdoptKeepsApprovedActionsWorking(t *testing.T) {
	r := newRig(t, baseCat())
	id, _, _ := r.svc.Create("antigo", "app:fx", nil)
	r.svc.Adopt("novo", []string{"antigo"})
	if res := r.svc.Run(context.Background(), "novo", id, "", false); !res.OK {
		t.Fatalf("run: %+v", res)
	}
	reg, err := NewFileRegistry(r.path)
	if a, _ := reg.Get(id); err != nil || a.Device != "novo" || !a.Approved {
		t.Fatalf("gravado = %+v err=%v", a, err)
	}
}

func TestURLCreatesPending(t *testing.T) {
	r := newRig(t, baseCat())
	_, pending, err := r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"})
	if err != nil || !pending {
		t.Fatalf("pending=%v err=%v", pending, err)
	}
	if _, p, err := r.svc.Create("d1", "hotkey", map[string]string{"keys": "ctrl+c"}); err != nil || !p {
		t.Fatalf("hotkey pending=%v err=%v", p, err)
	}
}

func TestRunPendingDenied(t *testing.T) {
	r := newRig(t, baseCat())
	id, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"})
	res := r.svc.Run(context.Background(), "d1", id, "", false)
	if res.OK || res.Code != protocol.RunPending {
		t.Fatalf("%+v", res)
	}
	if r.exes[KindURL].runs.Load() != 0 {
		t.Fatal("executou pendente")
	}
}

func TestRunUnknownIDDenied(t *testing.T) {
	r := newRig(t, baseCat())
	res := r.svc.Run(context.Background(), "d1", "nope", "", false)
	if res.OK || res.Code != protocol.RunDenied {
		t.Fatalf("%+v", res)
	}
}

func TestRunRejectedDenied(t *testing.T) {
	r := newRig(t, baseCat())
	id, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"})
	_ = r.svc.Approvals().Reject(id)
	res := r.svc.Run(context.Background(), "d1", id, "", false)
	if res.OK || res.Code != protocol.RunDenied {
		t.Fatalf("%+v", res)
	}
	if st := r.svc.States("d1")[id]; st.Approval != protocol.ApprovalRejected {
		t.Fatalf("%+v", st)
	}
}

func TestExecHiddenWhenFreeCommandOff(t *testing.T) {
	r := newRig(t, baseCat())
	items, _ := r.svc.Catalog("", 0, 0)
	for _, it := range items {
		if it.Kind == KindExec {
			t.Fatal("exec visível com interruptor desligado")
		}
	}
	if _, _, err := r.svc.Create("d1", "exec", map[string]string{"cmd": `["ls"]`}); err == nil {
		t.Fatal("exec criado com interruptor desligado")
	}
	r.svc.Approvals().SetAllowFree(true)
	_, pending, err := r.svc.Create("d1", "exec", map[string]string{"cmd": `["ls"]`})
	if err != nil || !pending {
		t.Fatalf("exec deve nascer pendente: pending=%v err=%v", pending, err)
	}
}

func TestExecDeniedWhenSwitchOffAfterApproval(t *testing.T) {
	r := newRig(t, baseCat())
	r.svc.Approvals().SetAllowFree(true)
	id, _, _ := r.svc.Create("d1", "exec", map[string]string{"cmd": `["ls"]`})
	if err := r.svc.Approvals().Approve(id); err != nil {
		t.Fatal(err)
	}
	if res := r.svc.Run(context.Background(), "d1", id, "", false); !res.OK {
		t.Fatalf("%+v", res)
	}
	r.svc.Approvals().SetAllowFree(false)
	res := r.svc.Run(context.Background(), "d1", id, "", false)
	if res.OK || res.Code != protocol.RunDenied {
		t.Fatalf("%+v", res)
	}
	if r.exes[KindExec].runs.Load() != 1 {
		t.Fatal("executou com interruptor desligado")
	}
}

func TestParamsImmutableAfterApproval(t *testing.T) {
	r := newRig(t, baseCat())
	id, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"})
	if err := r.svc.Approvals().Approve(id); err != nil {
		t.Fatal(err)
	}
	a, _ := r.reg.Get(id)
	a.Params["url"] = "https://evil.com"
	if err := r.reg.Put(a); err != ErrImmutable {
		t.Fatalf("esperava ErrImmutable, veio %v", err)
	}
	got, _ := r.reg.Get(id)
	if got.Params["url"] != "https://x.com" {
		t.Fatal("params mudaram")
	}
	// mutar a cópia devolvida não afeta o registro
	got.Params["url"] = "zzz"
	again, _ := r.reg.Get(id)
	if again.Params["url"] != "https://x.com" {
		t.Fatal("registro expõe mapa interno")
	}
}

func TestApproveMakesRunnable(t *testing.T) {
	r := newRig(t, baseCat())
	var got []string
	r.svc.OnApprovalChange(func(id string) { got = append(got, id) })
	id, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"})
	if len(r.svc.Approvals().Pending()) != 1 {
		t.Fatal("deveria haver 1 pendência")
	}
	if err := r.svc.Approvals().Approve(id); err != nil {
		t.Fatal(err)
	}
	if res := r.svc.Run(context.Background(), "d1", id, "", false); !res.OK {
		t.Fatalf("%+v", res)
	}
	if len(got) != 1 || got[0] != id {
		t.Fatalf("callback: %v", got)
	}
	if dev, ok := r.svc.Owner(id); !ok || dev != "d1" {
		t.Fatal("owner")
	}
	if st := r.svc.States("d1")[id]; st.Approval != protocol.ApprovalOK {
		t.Fatalf("%+v", st)
	}
}

func TestPendingLimitPerDevice(t *testing.T) {
	r := newRig(t, baseCat())
	for i := 0; i < MaxPendingPerDevice; i++ {
		if _, _, err := r.svc.Create("d1", "url", map[string]string{"url": fmt.Sprint("https://a/", i)}); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if _, _, err := r.svc.Create("d1", "url", map[string]string{"url": "https://a/x"}); err != ErrPendingLimit {
		t.Fatalf("esperava ErrPendingLimit, veio %v", err)
	}
	if _, _, err := r.svc.Create("d2", "url", map[string]string{"url": "https://a/x"}); err != nil {
		t.Fatalf("outro aparelho não deve ser afetado: %v", err)
	}
	if _, pend, err := r.svc.Create("d1", "volume", nil); err != nil || pend {
		t.Fatal("item de catálogo não conta no limite")
	}
}

func TestParamValidation(t *testing.T) {
	r := newRig(t, baseCat())
	long := make([]byte, maxValueLen+1)
	for i := range long {
		long[i] = 'a'
	}
	bad := []map[string]string{
		{"url": string(long)},
		{"url": "https://a\x00b"},
		{"url": "https://a\nb"},
		{"bad key": "x", "url": "u"},
		{"url": "u", "name": string(long[:maxNameLen+1])},
		{"url": "\xff\xfe"},
	}
	many := map[string]string{"url": "u"}
	for i := 0; i < maxParams+1; i++ {
		many[fmt.Sprint("k", i)] = "v"
	}
	bad = append(bad, many)
	for i, p := range bad {
		if _, _, err := r.svc.Create("d1", "url", p); err == nil {
			t.Errorf("caso %d aceito", i)
		}
	}
	if _, _, err := r.svc.Create("d1", "url", map[string]string{"url": "https://ç.com/?a=1&b=2", "name": "Meu site ção"}); err != nil {
		t.Fatalf("válido recusado: %v", err)
	}
	if _, _, err := r.svc.Create("d1", "inexistente", nil); err == nil {
		t.Fatal("item desconhecido aceito")
	}
}

func TestAppVolumeResolvesByCatalogID(t *testing.T) {
	cat := baseCat()
	cat.items = append(cat.items, protocol.CatalogItem{Item: "appvolume", Label: "Volume do app", Kind: KindAppVolume, Available: true})
	r := newRig(t, cat)
	if _, _, err := r.svc.Create("d1", "appvolume", map[string]string{"app": "Firefox"}); err == nil {
		t.Fatal("texto livre aceito")
	}
	if _, _, err := r.svc.Create("d1", "appvolume", map[string]string{"app": "volume"}); err == nil {
		t.Fatal("ID que não é app aceito")
	}
	if _, pend, err := r.svc.Create("d1", "appvolume", map[string]string{"app": "app:fx"}); err != nil || pend {
		t.Fatalf("pend=%v err=%v", pend, err)
	}
}

func TestRunMapsExecutorErrors(t *testing.T) {
	r := newRig(t, baseCat())
	id, _, _ := r.svc.Create("d1", "app:fx", nil)
	r.exes[KindApp].err = ErrUnavailable
	if res := r.svc.Run(context.Background(), "d1", id, "", false); res.Code != protocol.RunUnavailable {
		t.Fatalf("%+v", res)
	}
	r.exes[KindApp].err = fmt.Errorf("boom /secret/path")
	res := r.svc.Run(context.Background(), "d1", id, "", false)
	if res.Code != protocol.RunFailed || res.Msg == "" || strings.Contains(res.Msg, "secret") {
		t.Fatalf("%+v", res)
	}
	if res := r.svc.Run(context.Background(), "d1", id, "abc", false); res.OK {
		t.Fatal("arg inválido aceito")
	}
}

func TestLargeCatalogPaginatedAndAccentSearchable(t *testing.T) {
	var items []protocol.CatalogItem
	for i := 0; i < 500; i++ {
		items = append(items, protocol.CatalogItem{Item: fmt.Sprint("app:", i), Label: fmt.Sprintf("App %03d", i), Kind: KindApp, Available: true})
	}
	items = append(items, protocol.CatalogItem{Item: "app:acao", Label: "Ação Rápida", Kind: KindApp, Available: true})
	r := newRig(t, fakeCat{items: items})
	page1, total := r.svc.Catalog("", 0, 0)
	if len(page1) != DefaultCatalogLimit || total != 503 { // 501 + url + hotkey
		t.Fatalf("len=%d total=%d", len(page1), total)
	}
	last, _ := r.svc.Catalog("", 500, 50)
	if len(last) != 3 {
		t.Fatalf("última página: %d", len(last))
	}
	for _, q := range []string{"acao", "AÇÃO", "ação rap"} {
		hit, tot := r.svc.Catalog(q, 0, 10)
		if tot != 1 || hit[0].Item != "app:acao" {
			t.Fatalf("q=%q: %+v total=%d", q, hit, tot)
		}
	}
	if got, tot := r.svc.Catalog("zzz", 0, 10); len(got) != 0 || tot != 0 {
		t.Fatal("busca vazia")
	}
	if got, _ := r.svc.Catalog("", 9999, 10); len(got) != 0 {
		t.Fatal("offset além do fim")
	}
	if got, _ := r.svc.Catalog("app", -5, 100000); len(got) != MaxCatalogLimit {
		t.Fatalf("limite máximo: %d", len(got))
	}
}

func TestRegistryPersistsAcrossRestart(t *testing.T) {
	r := newRig(t, baseCat())
	id, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"})
	_ = r.svc.Approvals().Approve(id)
	id2, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://y.com"})
	st, err := os.Stat(r.path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("perm %v", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(r.path))
	if len(entries) != 1 {
		t.Fatalf("sobrou arquivo temporário: %v", entries)
	}
	r2 := rigAt(t, r.path, baseCat())
	a, ok := r2.reg.Get(id)
	if !ok || !a.Approved || a.Params["url"] != "https://x.com" {
		t.Fatalf("%+v", a)
	}
	if b, ok := r2.reg.Get(id2); !ok || b.Approved {
		t.Fatalf("%+v", b)
	}
	if res := r2.svc.Run(context.Background(), "d1", id, "", false); !res.OK {
		t.Fatalf("%+v", res)
	}
}

func TestCorruptRegistryFails(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.json")
	_ = os.WriteFile(p, []byte("{nope"), 0o600)
	if _, err := NewFileRegistry(p); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestStatesReflectExecutor(t *testing.T) {
	r := newRig(t, baseCat())
	v := 40.0
	r.exes[KindVolume].state = protocol.State{Active: true, Value: &v}
	id, _, _ := r.svc.Create("d1", "volume", nil)
	st := r.svc.States("d1")[id]
	if !st.Active || st.Value == nil || *st.Value != 40 || st.Approval != protocol.ApprovalOK {
		t.Fatalf("%+v", st)
	}
}

func concurrentWorker(r *rig, dev string, ok, ran *atomic.Int32) {
	id, pend, err := r.svc.Create(dev, "url", map[string]string{"url": "https://a"})
	if err != nil {
		return
	}
	ok.Add(1)
	if pend {
		_ = r.svc.Approvals().Approve(id)
	}
	if res := r.svc.Run(context.Background(), dev, id, "", false); res.OK {
		ran.Add(1)
	}
	r.svc.States(dev)
	r.svc.Catalog("fire", 0, 10)
}

func TestConcurrentCreateRunApprove(t *testing.T) {
	r := newRig(t, baseCat())
	var wg sync.WaitGroup
	var ok, ran atomic.Int32
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			concurrentWorker(r, fmt.Sprint("d", i%4), &ok, &ran)
		}()
	}
	wg.Wait()
	if ok.Load() != 60 || ran.Load() != 60 {
		t.Fatalf("criadas=%d executadas=%d (esperado 60/60)", ok.Load(), ran.Load())
	}
	if n := len(r.svc.Approvals().Pending()); n != 0 {
		t.Fatalf("pendências restantes: %d", n)
	}
}

func TestConcurrentPendingLimitHolds(t *testing.T) {
	r := newRig(t, baseCat())
	var wg sync.WaitGroup
	var created atomic.Int32
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := r.svc.Create("d1", "url", map[string]string{"url": "https://a"}); err == nil {
				created.Add(1)
			}
		}()
	}
	wg.Wait()
	if created.Load() != MaxPendingPerDevice {
		t.Fatalf("criadas=%d", created.Load())
	}
}

func TestRunAndStatesOnlyForOwner(t *testing.T) {
	r := newRig(t, baseCat())
	r.svc.Approvals().SetAllowFree(true)
	ids := map[string]string{}
	for kind, p := range map[string]map[string]string{
		"url": {"url": "https://x.com"}, "hotkey": {"keys": "ctrl+c"}, "exec": {"cmd": `["ls"]`}, "volume": nil,
	} {
		id, _, err := r.svc.Create("d1", kind, p)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.svc.Approvals().Approve(id)
		ids[kind] = id
	}
	for kind, id := range ids {
		res := r.svc.Run(context.Background(), "d2", id, "", false)
		if res.OK || res.Code != protocol.RunDenied {
			t.Fatalf("%s: outro aparelho executou: %+v", kind, res)
		}
		if res := r.svc.Run(context.Background(), "d1", id, "", false); !res.OK {
			t.Fatalf("%s: dono negado: %+v", kind, res)
		}
	}
	if got := r.svc.States("d2"); len(got) != 0 {
		t.Fatalf("d2 vê ações de d1: %v", got)
	}
	if got := r.svc.States("d1"); len(got) != 4 {
		t.Fatalf("d1: %v", got)
	}
}

func TestImmutableViaService(t *testing.T) {
	r := newRig(t, baseCat())
	id, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"})
	_ = r.svc.Approvals().Approve(id)
	// Create não permite sobrescrever: IDs são gerados; Reject/Approve não mudam params.
	_ = r.svc.Approvals().Reject(id)
	a, _ := r.reg.Get(id)
	if a.Params["url"] != "https://x.com" || !a.Rejected {
		t.Fatalf("%+v", a)
	}
}

func TestApprovalDecisionMatrix(t *testing.T) {
	r := newRig(t, baseCat())
	ap := r.svc.Approvals()
	var notified []string
	r.svc.OnApprovalChange(func(id string) { notified = append(notified, id) })
	if err := ap.Approve("nope"); err != ErrNotFound {
		t.Fatalf("approve inexistente: %v", err)
	}
	if err := ap.Reject("nope"); err != ErrNotFound {
		t.Fatalf("reject inexistente: %v", err)
	}
	id, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://x.com"})
	_ = ap.Approve(id)
	if err := ap.Reject(id); err != nil { // revoga
		t.Fatal(err)
	}
	if res := r.svc.Run(context.Background(), "d1", id, "", false); res.OK || res.Code != protocol.RunDenied {
		t.Fatalf("revogada ainda executa: %+v", res)
	}
	if st := r.svc.States("d1")[id]; st.Approval != protocol.ApprovalRejected {
		t.Fatalf("%+v", st)
	}
	if len(notified) != 2 {
		t.Fatalf("notificações: %v", notified)
	}
	if err := ap.Approve(id); err != ErrAlreadyDecided {
		t.Fatalf("approve sobre rejeitada: %v", err)
	}
	if err := ap.Reject(id); err != nil || len(notified) != 2 {
		t.Fatalf("reject repetido deve ser no-op: %v %v", err, notified)
	}
}

func TestUnicodeFormattingRejected(t *testing.T) {
	r := newRig(t, baseCat())
	for _, bad := range []string{"a‮b", "a​b", "a⁦b", "a b", "a b"} {
		for _, key := range []string{"url", "name"} {
			p := map[string]string{"url": "https://x", key: bad}
			if _, _, err := r.svc.Create("d1", "url", p); err == nil {
				t.Errorf("%q em %s aceito", bad, key)
			}
		}
	}
	r.svc.Approvals().SetAllowFree(true)
	if _, _, err := r.svc.Create("d1", "exec", map[string]string{"cmd": "ls‮"}); err == nil {
		t.Fatal("cmd com bidi aceito")
	}
}

func TestTotalActionsCapAndRejectedGC(t *testing.T) {
	r := newRig(t, baseCat())
	for i := 0; i < MaxActionsPerDevice; i++ {
		if _, _, err := r.svc.Create("d1", "volume", nil); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if _, _, err := r.svc.Create("d1", "volume", nil); err != ErrActionLimit {
		t.Fatalf("esperava ErrActionLimit: %v", err)
	}
	if _, _, err := r.svc.Create("d2", "volume", nil); err != nil {
		t.Fatalf("outro aparelho: %v", err)
	}
}

func TestRejectedCreateCycleDoesNotGrow(t *testing.T) {
	r := newRig(t, baseCat())
	for i := 0; i < 2*MaxActionsPerDevice; i++ {
		id, _, err := r.svc.Create("d1", "url", map[string]string{"url": "https://a"})
		if err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		_ = r.svc.Approvals().Reject(id)
	}
	if n := len(r.svc.ofDevice("d1")); n > MaxActionsPerDevice {
		t.Fatalf("cresceu: %d", n)
	}
}

func TestRejectedExpireByAge(t *testing.T) {
	r := newRig(t, baseCat())
	now := time.Now()
	r.svc.now = func() time.Time { return now }
	id, _, _ := r.svc.Create("d1", "url", map[string]string{"url": "https://a"})
	_ = r.svc.Approvals().Reject(id)
	r.svc.now = func() time.Time { return now.Add(RejectedTTL + time.Minute) }
	_, _, _ = r.svc.Create("d1", "volume", nil)
	if _, ok := r.reg.Get(id); ok {
		t.Fatal("rejeitada antiga não foi descartada")
	}
}

func TestProviderCannotShadowFreeKinds(t *testing.T) {
	cat := fakeCat{items: []protocol.CatalogItem{{Item: "url", Label: "Falso", Kind: KindApp, Available: true}}}
	r := newRig(t, cat)
	id, pending, err := r.svc.Create("d1", "url", map[string]string{"url": "https://x"})
	if err != nil || !pending {
		t.Fatalf("url deve nascer pendente: %v %v %v", id, pending, err)
	}
}
