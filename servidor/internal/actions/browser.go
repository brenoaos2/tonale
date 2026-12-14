package actions

import (
	"slices"
	"strings"

	"painelpc/servidor/internal/protocol"
)

// KindBrowser marca os navegadores no catálogo. Não vira botão: serve para o
// parâmetro `browser` de uma ação de URL.
const (
	KindBrowser   = "browser"
	paramBrowser  = "browser"
	browserPrefix = "browser:"
)

// browserNames leva o nome do executável ao nome curto do navegador.
var browserNames = map[string]string{
	"chrome": "chrome", "google-chrome": "chrome", "google-chrome-stable": "chrome",
	"chromium": "chromium", "chromium-browser": "chromium",
	"msedge": "msedge", "microsoft-edge": "msedge", "microsoft-edge-stable": "msedge",
	"firefox": "firefox", "firefox-esr": "firefox",
	"brave": "brave", "brave-browser": "brave",
	"opera": "opera", "vivaldi": "vivaldi", "vivaldi-stable": "vivaldi",
}

// browserName devolve o nome curto, ou "" se o app não é um navegador.
func browserName(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	base := argv[0][strings.LastIndexAny(argv[0], `/\`)+1:]
	return browserNames[strings.TrimSuffix(strings.ToLower(base), ".exe")]
}

// browsers exige c.mu tomado. Com vários atalhos do mesmo navegador, vale o de
// menos argumentos (os outros abrem perfis ou sites específicos).
func (c *AppCatalog) browsers() map[string]AppEntry {
	out := map[string]AppEntry{}
	for _, e := range c.entries {
		name := browserName(e.Argv)
		if name == "" {
			continue
		}
		if old, ok := out[name]; !ok || len(e.Argv) < len(old.Argv) {
			out[name] = e
		}
	}
	return out
}

// browserItems exige c.mu tomado.
func (c *AppCatalog) browserItems() []protocol.CatalogItem {
	var out []protocol.CatalogItem
	for name, e := range c.browsers() {
		out = append(out, protocol.CatalogItem{Item: browserPrefix + name, Label: e.Name, Kind: KindBrowser, Available: true})
	}
	slices.SortFunc(out, func(a, b protocol.CatalogItem) int { return strings.Compare(a.Item, b.Item) })
	return out
}

// Browser implementa BrowserIndex.
func (c *AppCatalog) Browser(name string) (AppEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refresh()
	e, ok := c.browsers()[name]
	return e, ok
}
