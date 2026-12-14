package actions

import (
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"painelpc/servidor/internal/protocol"
)

// Paginação do catálogo.
const (
	DefaultCatalogLimit = 50
	MaxCatalogLimit     = 200
)

// CatalogProvider lista os itens do catálogo do SO (apps instalados, volume, mídia...).
type CatalogProvider interface {
	Items() []protocol.CatalogItem
}

// Normalize tira acentos e caixa para a busca.
func Normalize(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(out)
}

func searchCatalog(items []protocol.CatalogItem, q string, offset, limit int) ([]protocol.CatalogItem, int) {
	nq := Normalize(strings.TrimSpace(q))
	var hit []protocol.CatalogItem
	for _, it := range items {
		if nq == "" || strings.Contains(Normalize(it.Label), nq) {
			hit = append(hit, it)
		}
	}
	sort.SliceStable(hit, func(i, j int) bool { return Normalize(hit[i].Label) < Normalize(hit[j].Label) })
	return page(hit, offset, limit), len(hit)
}

func page(items []protocol.CatalogItem, offset, limit int) []protocol.CatalogItem {
	if limit <= 0 {
		limit = DefaultCatalogLimit
	}
	if limit > MaxCatalogLimit {
		limit = MaxCatalogLimit
	}
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return []protocol.CatalogItem{}
	}
	end := min(offset+limit, len(items))
	return append([]protocol.CatalogItem{}, items[offset:end]...)
}
