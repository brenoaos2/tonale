package actions

import (
	"context"
	"path/filepath"
	"testing"
)

// savedPreset grava um comando, confere as recusas e devolve o arquivo relido.
func savedPreset(t *testing.T) *Presets {
	t.Helper()
	path := filepath.Join(t.TempDir(), "presets.json")
	p, err := OpenPresets(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Add(Preset{Name: " Bloco ", Kind: KindExec, Value: `["notepad.exe"]`}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Preset{
		{Name: "", Kind: KindHotkey, Value: "ctrl+c"},
		{Name: "x", Kind: KindExec, Value: "notepad"},
		{Name: "x", Kind: KindApp, Value: "y"},
	} {
		if p.Add(bad) == nil {
			t.Fatal("deveria recusar", bad)
		}
	}
	reloaded, err := OpenPresets(path)
	if err != nil || len(reloaded.List()) != 1 || reloaded.List()[0].Name != "Bloco" {
		t.Fatal(err, reloaded.List())
	}
	return reloaded
}

func TestPresetBecomesApprovedButtonWithoutFreeExec(t *testing.T) {
	presets := savedPreset(t)
	runner := &presetRunner{}
	reg, err := NewFileRegistry(filepath.Join(t.TempDir(), "actions.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(reg, fakeCat{}, []Executor{ExecExecutor{Runner: runner}}, NewApprovals(reg))
	s.SetPresets(presets)
	saved := presets.List()[0]
	item := presetPrefix + saved.ID
	if found, _ := s.Catalog("bloco", 0, 10); len(found) != 1 || found[0].Item != item || found[0].Kind != KindExec {
		t.Fatal(found)
	}
	id, pending, err := s.Create("d1", item, map[string]string{paramCmd: `["outro.exe"]`})
	if err != nil || pending {
		t.Fatal(pending, err)
	}
	if res := s.Run(context.Background(), "d1", id, "", false); !res.OK {
		t.Fatal(res)
	}
	if len(runner.argv) != 1 || runner.argv[0] != "notepad.exe" {
		t.Fatal("o app não pode trocar o comando", runner.argv)
	}
	if !runner.detached {
		t.Fatal("o programa aberto não pode ser encerrado pelo prazo")
	}
	if err := presets.Delete(saved.ID); err != nil {
		t.Fatal(err)
	}
	if res := s.Run(context.Background(), "d1", id, "", false); res.OK {
		t.Fatal("atalho removido não roda")
	}
}

type presetRunner struct {
	argv     []string
	detached bool
}

func (r *presetRunner) Start(argv, _ []string) error {
	r.argv, r.detached = argv, true
	return nil
}
func (r *presetRunner) Run(_ context.Context, a []string) error { r.argv = a; return nil }
