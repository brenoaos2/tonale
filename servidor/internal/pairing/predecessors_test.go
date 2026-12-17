package pairing

import (
	"slices"
	"testing"
	"time"
)

func TestPredecessorsAreRevokedOlderSameName(t *testing.T) {
	at := func(s int) time.Time { return time.Unix(int64(s), 0) }
	p := &Pairing{devices: []Device{
		{ID: "velho", Name: "Celular", Revoked: true, CreatedAt: at(1)},
		{ID: "ativo", Name: "Celular", CreatedAt: at(2)},
		{ID: "outro", Name: "Tablet", Revoked: true, CreatedAt: at(3)},
		{ID: "novo", Name: "Celular", CreatedAt: at(4)},
	}}
	if got := p.Predecessors("novo"); !slices.Equal(got, []string{"velho"}) {
		t.Fatalf("got %v", got)
	}
	if got := p.Predecessors("velho"); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}
