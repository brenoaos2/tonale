package actions

import (
	"sync"
	"sync/atomic"
	"time"
)

// Approvals decide pendências e guarda o interruptor de comando livre.
type Approvals struct {
	reg       Registry
	allowFree atomic.Bool
	mu        sync.Mutex // serializa decisões e a leitura de onChange
	onChange  func(id string)
}

// NewApprovals cria o controle de aprovações sobre reg.
func NewApprovals(reg Registry) *Approvals { return &Approvals{reg: reg} }

// SetAllowFree liga ou desliga o comando livre (exec).
func (a *Approvals) SetAllowFree(v bool) { a.allowFree.Store(v) }

// AllowFree diz se o comando livre está ligado.
func (a *Approvals) AllowFree() bool { return a.allowFree.Load() }

// OnChange registra o callback chamado depois de aprovar ou rejeitar.
func (a *Approvals) OnChange(f func(id string)) {
	a.mu.Lock()
	a.onChange = f
	a.mu.Unlock()
}

// Pending lista as ações aguardando decisão.
func (a *Approvals) Pending() []Action {
	var out []Action
	for _, x := range a.reg.All() {
		if !x.Approved && !x.Rejected {
			out = append(out, x)
		}
	}
	return out
}

// Approve aprova uma ação pendente. Aprovar de novo é idempotente; aprovar
// uma ação rejeitada devolve ErrAlreadyDecided.
func (a *Approvals) Approve(id string) error { return a.decide(id, true) }

// Reject rejeita uma ação pendente ou REVOGA uma já aprovada.
func (a *Approvals) Reject(id string) error { return a.decide(id, false) }

func (a *Approvals) decide(id string, approve bool) error {
	a.mu.Lock()
	x, ok := a.reg.Get(id)
	if !ok {
		a.mu.Unlock()
		return ErrNotFound
	}
	if skip, err := conflict(x, approve); skip {
		a.mu.Unlock()
		return err
	}
	x.Approved, x.Rejected = approve, !approve
	x.DecidedAt = time.Now().Unix()
	if err := a.reg.Put(x); err != nil {
		a.mu.Unlock()
		return err
	}
	cb := a.onChange
	a.mu.Unlock()
	if cb != nil {
		cb(id)
	}
	return nil
}

// conflict diz se a decisão não deve gravar nada e qual erro devolver.
func conflict(x Action, approve bool) (bool, error) {
	switch {
	case approve && x.Approved:
		return true, nil
	case approve && x.Rejected:
		return true, ErrAlreadyDecided
	case !approve && x.Rejected:
		return true, nil
	}
	return false, nil
}
