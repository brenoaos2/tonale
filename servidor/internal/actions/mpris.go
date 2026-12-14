package actions

import "sort"

// pickPlayer escolhe o player que está tocando; sem nenhum, o primeiro por ordem de nome.
func pickPlayer(names []string, status func(string) string) (string, bool) {
	if len(names) == 0 {
		return "", false
	}
	sorted := append([]string{}, names...)
	sort.Strings(sorted)
	for _, n := range sorted {
		if status(n) == "Playing" {
			return n, true
		}
	}
	return sorted[0], true
}
