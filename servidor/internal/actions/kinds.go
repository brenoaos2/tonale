// Package actions guarda as ações do deck, o catálogo, as aprovações e o serviço que as executa.
package actions

import (
	"context"
	"errors"
	"time"

	"painelpc/servidor/internal/protocol"
)

// Tipos (Kind) de ação.
const (
	KindApp       = "app"
	KindVolume    = "volume"
	KindMute      = "mute"
	KindMedia     = "media"
	KindAppVolume = "appvolume"
	KindURL       = "url"
	KindHotkey    = "hotkey"
	KindExec      = "exec"
)

// Erros de domínio.
var (
	ErrUnavailable    = errors.New("ação indisponível")
	ErrImmutable      = errors.New("parâmetros de ação aprovada são imutáveis")
	ErrPendingLimit   = errors.New("limite de pendências do aparelho atingido")
	ErrInvalid        = errors.New("parâmetros inválidos")
	ErrNotAllowed     = errors.New("item não permitido")
	ErrNotFound       = errors.New("ação não encontrada")
	ErrAlreadyDecided = errors.New("ação já decidida")
	ErrActionLimit    = errors.New("limite de ações do aparelho atingido")
)

// MaxPendingPerDevice é o teto de ações pendentes por aparelho.
const MaxPendingPerDevice = 20

// MaxActionsPerDevice é o teto total de ações por aparelho; RejectedTTL é a
// idade a partir da qual ações rejeitadas são descartadas.
const (
	MaxActionsPerDevice = 200
	RejectedTTL         = 10 * time.Minute
)

// Action é uma ação criada por um aparelho.
type Action struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Item     string            `json:"item"`
	Device   string            `json:"device"`
	Params   map[string]string `json:"params,omitempty"`
	Approved bool              `json:"approved"`
	Rejected bool              `json:"rejected,omitempty"`
	// DecidedAt: instante (Unix s) da última decisão do admin.
	DecidedAt int64 `json:"decidedAt,omitempty"`
}

// Approval devolve o estado de aprovação no formato do protocolo.
func (a Action) Approval() string {
	switch {
	case a.Rejected:
		return protocol.ApprovalRejected
	case a.Approved:
		return protocol.ApprovalOK
	default:
		return protocol.ApprovalPending
	}
}

func (a Action) clone() Action {
	a.Params = cloneParams(a.Params)
	return a
}

func cloneParams(p map[string]string) map[string]string {
	if p == nil {
		return nil
	}
	out := make(map[string]string, len(p))
	for k, v := range p {
		out[k] = v
	}
	return out
}

// Executor executa um Kind de ação.
type Executor interface {
	Kind() string
	Run(ctx context.Context, a Action, arg *float64, force bool) error
	State(a Action) (protocol.State, bool)
}

// catalogKinds são os kinds que vêm do catálogo e nascem aprovados.
var catalogKinds = map[string]bool{
	KindApp: true, KindVolume: true, KindMute: true, KindMedia: true, KindAppVolume: true,
	KindA11y: true, KindMic: true, KindMicMute: true,
}
