package pairing

import (
	"testing"
	"time"

	"painelpc/servidor/internal/clock"
)

func TestRenameSurvivesRepairingAndKeepsHeritage(t *testing.T) {
	dir := t.TempDir()
	clk := clock.NewFake(time.Unix(1000, 0))
	p, err := New(dir, clk)
	if err != nil {
		t.Fatal(err)
	}
	pair := func() string {
		cred, err := p.Redeem(p.NewToken(time.Minute), "Meu celular")
		if err != nil {
			t.Fatal(err)
		}
		id, _ := p.Authenticate(cred)
		return id
	}
	old := pair()
	if err := p.Rename(old, "  Da mesa "); err != nil {
		t.Fatal(err)
	}
	if err := p.Revoke(old); err != nil {
		t.Fatal(err)
	}
	if p.Rename(old, "x") != ErrUnknownDevice || p.Rename("nada", "x") != ErrUnknownDevice {
		t.Fatal("revogado ou inexistente não se renomeia")
	}
	clk.Advance(time.Second)
	cur := pair()
	reloaded, _ := New(dir, clk)
	for _, d := range reloaded.Devices() {
		if d.ID == cur && d.Label() != "Da mesa" {
			t.Fatalf("label = %q", d.Label())
		}
	}
	if got := p.Predecessors(cur); len(got) != 1 || got[0] != old {
		t.Fatalf("herança = %v", got)
	}
}
