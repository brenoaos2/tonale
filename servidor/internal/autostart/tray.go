package autostart

// TrayHandlers são as ações do menu da bandeja.
type TrayHandlers struct {
	Open func() // "Abrir painel"
	Quit func() // "Sair": deve cancelar o contexto do servidor
}
