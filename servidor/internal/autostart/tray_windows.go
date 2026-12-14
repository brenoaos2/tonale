package autostart

import (
	"context"

	"github.com/getlantern/systray"
)

// RunTray mostra o ícone na bandeja e bloqueia até ctx ser cancelado ou "Sair".
// Deve ser chamado da thread principal (o main faz runtime.LockOSThread no init).
func RunTray(ctx context.Context, h TrayHandlers) {
	systray.Run(func() { onReady(ctx, h) }, func() {})
}

func onReady(ctx context.Context, h TrayHandlers) {
	if ico, err := BuildICO(); err == nil {
		systray.SetIcon(ico)
	}
	systray.SetTitle("Tonale")
	systray.SetTooltip("Tonale")
	open := systray.AddMenuItem("Abrir painel", "Abre a página de administração")
	quit := systray.AddMenuItem("Sair", "Encerra o Tonale")
	go trayLoop(ctx, h, open, quit)
}

func trayLoop(ctx context.Context, h TrayHandlers, open, quit *systray.MenuItem) {
	for {
		select {
		case <-open.ClickedCh:
			if h.Open != nil {
				go h.Open()
			}
		case <-quit.ClickedCh:
			if h.Quit != nil {
				h.Quit()
			}
			systray.Quit()
			return
		case <-ctx.Done():
			systray.Quit()
			return
		}
	}
}
