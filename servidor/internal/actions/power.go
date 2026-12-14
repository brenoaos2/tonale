package actions

import (
	"context"
	"log/slog"
	"time"

	"painelpc/servidor/internal/protocol"
)

// KindPower desliga ou reinicia o PC. Exige aprovação no PC.
const (
	KindPower     = "power"
	itemShutdown  = "power:shutdown"
	itemRestart   = "power:restart"
	itemWSL       = "power:wsl"
	powerDelay    = 2 * time.Second
	powerDeadline = 30 * time.Second
)

// PowerCatalog lista desligar, reiniciar e, no Windows, reiniciar o WSL.
type PowerCatalog struct{ WSL bool }

// Items implementa CatalogProvider.
func (c PowerCatalog) Items() []protocol.CatalogItem {
	items := []protocol.CatalogItem{
		{Item: itemShutdown, Label: "Desligar o PC", Kind: KindPower, Icon: "power", Available: true},
		{Item: itemRestart, Label: "Reiniciar o PC", Kind: KindPower, Icon: "restart", Available: true},
	}
	if c.WSL {
		items = append(items, protocol.CatalogItem{Item: itemWSL, Label: "Reiniciar o WSL", Kind: KindPower, Icon: "wsl", Available: true})
	}
	return items
}

// PowerExecutor implementa o kind power com argv fixo, sem shell. A espera dá
// tempo de a resposta chegar ao celular.
type PowerExecutor struct {
	Runner     Runner
	GOOS       string
	SystemRoot string
	Delay      time.Duration
}

// NewPowerExecutor monta o executor real.
func NewPowerExecutor(r Runner, goos, systemRoot string) PowerExecutor {
	return PowerExecutor{Runner: r, GOOS: goos, SystemRoot: systemRoot, Delay: powerDelay}
}

// Kind implementa Executor.
func (PowerExecutor) Kind() string { return KindPower }

// argv: no Windows, `/t 0` não força o fechamento dos programas.
func (x PowerExecutor) argv(item string) ([]string, bool) {
	if item == itemWSL { // encerra todas as distros; voltam quando usadas
		return []string{x.SystemRoot + `\System32\wsl.exe`, "--shutdown"}, x.GOOS == "windows"
	}
	flag, verb := "/s", "poweroff"
	switch item {
	case itemShutdown:
	case itemRestart:
		flag, verb = "/r", "reboot"
	default:
		return nil, false
	}
	if x.GOOS == "windows" {
		return []string{x.SystemRoot + `\System32\shutdown.exe`, flag, "/t", "0"}, true
	}
	return []string{"systemctl", verb}, true
}

// Run implementa Executor.
func (x PowerExecutor) Run(_ context.Context, a Action, _ *float64, _ bool) error {
	argv, ok := x.argv(a.Item)
	if !ok {
		return ErrNotAllowed
	}
	time.AfterFunc(x.Delay, func() {
		ctx, cancel := context.WithTimeout(context.Background(), powerDeadline)
		defer cancel()
		if err := x.Runner.Run(ctx, argv); err != nil {
			slog.Warn("energia: comando falhou", "cause", err.Error())
		}
	})
	return nil
}

// State implementa Executor.
func (PowerExecutor) State(Action) (protocol.State, bool) { return protocol.State{}, true }
