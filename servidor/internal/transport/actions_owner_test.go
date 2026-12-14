package transport

import (
	"context"
	"path/filepath"
	"testing"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/protocol"
)

type ownerCat struct{}

func (ownerCat) Items() []protocol.CatalogItem { return nil }

type okURLExe struct{}

func (okURLExe) Kind() string { return actions.KindURL }
func (okURLExe) Run(context.Context, actions.Action, *float64, bool) error {
	return nil
}
func (okURLExe) State(actions.Action) (protocol.State, bool) { return protocol.State{}, true }

func TestDeviceCannotRunOrSeeOtherDevicesAction(t *testing.T) {
	reg, err := actions.NewFileRegistry(filepath.Join(t.TempDir(), "a.json"))
	if err != nil {
		t.Fatal(err)
	}
	appr := actions.NewApprovals(reg)
	svc := actions.NewService(reg, ownerCat{}, []actions.Executor{okURLExe{}}, appr)
	e := newEnvActions(t, nil, svc)

	c1, _ := e.pairNew("um")
	c2, _ := e.pairNew("dois")

	send(t, c1, `{"t":"create","v":3,"item":"url","params":{"url":"https://x.com"}}`)
	p, ok := recv(t, c1).(protocol.Pending)
	if !ok {
		t.Fatal("esperava pending")
	}
	if err := appr.Approve(p.ID); err != nil {
		t.Fatal(err)
	}
	drainApproval(t, c1) // a decisão é empurrada ao dono

	send(t, c2, `{"t":"run","v":3,"id":"`+p.ID+`"}`)
	if res, ok := recv(t, c2).(protocol.RunRes); !ok || res.OK || res.Code != protocol.RunDenied {
		t.Fatalf("aparelho 2 executou ação do 1: %+v", res)
	}
	send(t, c1, `{"t":"run","v":3,"id":"`+p.ID+`"}`)
	if res, ok := recv(t, c1).(protocol.RunRes); !ok || !res.OK {
		t.Fatalf("dono negado: %+v", res)
	}

	send(t, c2, `{"t":"sub","v":3,"topic":"deck"}`)
	if st, ok := recv(t, c2).(protocol.States); !ok || len(st.Map) != 0 {
		t.Fatalf("aparelho 2 vê ações do 1: %+v", st)
	}
	send(t, c1, `{"t":"sub","v":3,"topic":"deck"}`)
	if st, ok := recv(t, c1).(protocol.States); !ok || len(st.Map) != 1 {
		t.Fatalf("dono não vê a própria ação: %+v", st)
	}
}
