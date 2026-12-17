package actions

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"painelpc/servidor/internal/protocol"
)

// ValidateURL aceita só http/https com host.
func ValidateURL(raw string) (string, error) {
	if raw == "" || raw != strings.TrimSpace(raw) {
		return "", ErrInvalid
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "", ErrInvalid
	}
	if s := strings.ToLower(u.Scheme); s != "http" && s != "https" {
		return "", ErrInvalid
	}
	return raw, nil
}

// urlArgv monta o argv fixo para abrir a URL no navegador padrão, sem shell.
func urlArgv(goos, u string) []string {
	if goos == "windows" {
		return []string{"rundll32", "url.dll,FileProtocolHandler", u}
	}
	return []string{"xdg-open", u}
}

// BrowserIndex acha um navegador instalado pelo nome curto.
type BrowserIndex interface {
	Browser(name string) (AppEntry, bool)
}

// URLExecutor implementa o kind url.
type URLExecutor struct {
	Runner   Runner
	GOOS     string
	Browsers BrowserIndex // nil: só o navegador padrão
	Tabs     Tabs         // nil: sempre abre uma aba nova
	Raise    func(title string)
}

// command monta o argv: navegador escolhido ou o padrão do sistema. A URL já
// validada começa com o esquema, então nunca vira opção do programa.
func (x URLExecutor) command(browser, u string) ([]string, []string, error) {
	if browser == "" {
		return urlArgv(x.GOOS, u), nil, nil
	}
	if x.Browsers == nil {
		return nil, nil, ErrUnavailable
	}
	e, ok := x.Browsers.Browser(browser)
	if !ok {
		return nil, nil, ErrUnavailable
	}
	return append(slices.Clone(e.Argv), u), e.Env, nil
}

// Kind implementa Executor.
func (URLExecutor) Kind() string { return KindURL }

// Run implementa Executor.
func (x URLExecutor) Run(ctx context.Context, a Action, _ *float64, _ bool) error {
	u, err := ValidateURL(a.Params[paramURL])
	if err != nil {
		return err
	}
	if x.focusOpen(ctx, u) {
		return nil
	}
	argv, env, err := x.command(a.Params[paramBrowser], u)
	if err != nil {
		return err
	}
	return x.Runner.Start(argv, env)
}

// State implementa Executor.
func (URLExecutor) State(Action) (protocol.State, bool) { return protocol.State{}, true }
