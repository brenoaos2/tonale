package actions

import (
	"slices"
	"strings"
)

// Apps empacotados (Microsoft Store/MSIX) não têm atalho nem caminho fixo: são
// identificados pelo AppUserModelID (`Familia_hash!App`).

// isPackagedID diz se o id é de um app empacotado.
func isPackagedID(aumid string) bool {
	family, app, ok := strings.Cut(aumid, "!")
	return ok && family != "" && app != ""
}

// packagedEntry monta a entrada de catálogo de um app empacotado.
func packagedEntry(name, aumid string) AppEntry {
	return AppEntry{ID: appID("aumid:" + aumid), Name: name, AUMID: aumid}
}

// mergeApps junta os empacotados aos atalhos; com o mesmo nome, vale o atalho.
func mergeApps(shortcuts, packaged []AppEntry) []AppEntry {
	seen := map[string]bool{}
	for _, e := range shortcuts {
		seen[strings.ToLower(e.Name)] = true
	}
	out := slices.Clone(shortcuts)
	for _, e := range packaged {
		if name := strings.ToLower(e.Name); !seen[name] {
			seen[name] = true
			out = append(out, e)
		}
	}
	return out
}

// procNamesOf devolve os executáveis em uso pelo app (o empacotado só é
// conhecido enquanto roda), para achar as sessões de áudio dele.
func procNamesOf(procs []Proc, e AppEntry) []string {
	var out []string
	for _, p := range procs {
		if k := procKey(p.Name); e.matches(p) && k != "" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}
