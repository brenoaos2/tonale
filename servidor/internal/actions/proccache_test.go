package actions

import (
	"strconv"
	"testing"
)

type countProcs struct{ n int }

func (c *countProcs) List() ([]Proc, error) {
	c.n++
	return []Proc{{PID: 100, Name: "app"}}, nil
}

// Muitos botões de app num mesmo ciclo têm de custar uma listagem só.
func TestStatesListProcessesOnce(t *testing.T) {
	inner := &countProcs{}
	cache := &CachedProcs{Inner: inner}
	idx := fakeIndex{}
	x := &AppExecutor{Index: idx, Procs: inner, Watch: cache}
	for i := range 16 {
		id := "app:" + strconv.Itoa(i)
		idx[id] = AppEntry{ID: id, ProcNames: []string{"app"}}
		if st, ok := x.State(Action{Item: id}); !ok || !st.Active {
			t.Fatalf("state = %+v %v", st, ok)
		}
	}
	if inner.n != 1 {
		t.Fatalf("listagens = %d", inner.n)
	}
	cache.Reset()
	x.State(Action{Item: "app:0"})
	if inner.n != 2 {
		t.Fatalf("depois do Reset: %d", inner.n)
	}
}
