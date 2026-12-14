//go:build !windows

package autostart

import "context"

// RunTray no Linux não tem bandeja: só espera o fim do contexto.
func RunTray(ctx context.Context, _ TrayHandlers) { <-ctx.Done() }
