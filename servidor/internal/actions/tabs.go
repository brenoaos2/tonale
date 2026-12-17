package actions

import "context"

// Tabs é a extensão do navegador: foca a aba de um endereço.
type Tabs interface {
	// FocusTab devolve o título da aba focada; falso se ela não existe.
	FocusTab(ctx context.Context, url string) (string, bool)
}

// titleFinder é o gerenciador de janelas que sabe procurar pelo título.
type titleFinder interface {
	FindTitle(pids []int, title string) (Window, bool, error)
}

// BrowserRaiser traz para a frente a janela do navegador que mostra a aba: o
// navegador sozinho não passa na frente de outros programas no Windows.
func BrowserRaiser(procs ProcessLister, win WindowManager) func(title string) {
	finder, ok := win.(titleFinder)
	if !ok {
		return nil
	}
	return func(title string) {
		list, err := procs.List()
		if err != nil || title == "" {
			return
		}
		var pids []int
		for _, p := range list {
			if browserName([]string{p.Name}) != "" {
				pids = append(pids, p.PID)
			}
		}
		if w, found, err := finder.FindTitle(pids, title); err == nil && found {
			_ = win.Activate(w)
		}
	}
}

// focusOpen tenta a aba já aberta; verdadeiro se não é preciso abrir outra.
func (x URLExecutor) focusOpen(ctx context.Context, url string) bool {
	if x.Tabs == nil {
		return false
	}
	title, ok := x.Tabs.FocusTab(ctx, url)
	if ok && x.Raise != nil {
		x.Raise(title)
	}
	return ok
}
