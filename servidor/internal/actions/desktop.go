package actions

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// desktopEntry é o que interessa de um arquivo .desktop.
type desktopEntry struct {
	Name   string
	Exec   string
	Icon   string
	Hidden bool
}

// parseDesktop lê o grupo [Desktop Entry]. Só aceita Type=Application.
func parseDesktop(data string) (desktopEntry, bool) {
	var e desktopEntry
	inMain, isApp := false, false
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inMain = line == "[Desktop Entry]"
			continue
		}
		if !inMain {
			continue
		}
		isApp = applyDesktopKey(&e, line) || isApp
	}
	return e, isApp && e.Name != "" && e.Exec != ""
}

// applyDesktopKey aplica uma linha chave=valor e devolve true se era Type=Application.
func applyDesktopKey(e *desktopEntry, line string) bool {
	k, v, ok := strings.Cut(line, "=")
	if !ok {
		return false
	}
	switch k {
	case "Type":
		return v == "Application"
	case "Name":
		e.Name = v
	case "Exec":
		e.Exec = v
	case "Icon":
		e.Icon = v
	case "NoDisplay", "Hidden":
		e.Hidden = e.Hidden || v == "true"
	}
	return false
}

// fieldCodes são os códigos %x do Exec que a gente remove (não há arquivos para passar).
const fieldCodes = "fFuUdDnNickvm"

// parseDesktopExec interpreta o campo Exec para argv e variáveis de ambiente, sem shell.
// Trata aspas duplas e escapes, remove códigos de campo (%f %U ...), converte %% em %
// e absorve o prefixo "env VAR=valor".
func parseDesktopExec(exec string) (argv, env []string) {
	for _, tok := range splitDesktopExec(exec) {
		if w, keep := stripFieldCodes(tok); keep {
			argv = append(argv, w)
		}
	}
	return takeEnvPrefix(argv)
}

// splitDesktopExec separa por espaços respeitando aspas duplas e a barra invertida dentro delas.
func splitDesktopExec(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote, started := false, false
	flush := func() {
		if started {
			out = append(out, cur.String())
		}
		cur.Reset()
		started = false
	}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case inQuote && r == '\\' && i+1 < len(rs):
			i++
			cur.WriteRune(rs[i])
		case r == '"':
			inQuote, started = !inQuote, true
		case !inQuote && (r == ' ' || r == '\t'):
			flush()
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	flush()
	return out
}

// stripFieldCodes remove %x do token. keep=false se o token era só um código.
func stripFieldCodes(tok string) (string, bool) {
	var b strings.Builder
	removed := false
	rs := []rune(tok)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '%' || i+1 >= len(rs) {
			b.WriteRune(rs[i])
			continue
		}
		i++
		switch {
		case rs[i] == '%':
			b.WriteRune('%')
		case strings.ContainsRune(fieldCodes, rs[i]):
			removed = true
		default:
			b.WriteRune('%')
			b.WriteRune(rs[i])
		}
	}
	if removed && b.Len() == 0 {
		return "", false
	}
	return b.String(), true
}

func takeEnvPrefix(argv []string) ([]string, []string) {
	if len(argv) == 0 || (argv[0] != "env" && filepath.Base(argv[0]) != "env") {
		return argv, nil
	}
	i := 1
	var env []string
	for i < len(argv) && isEnvAssign(argv[i]) {
		env = append(env, argv[i])
		i++
	}
	return argv[i:], env
}

func isEnvAssign(s string) bool {
	k, _, ok := strings.Cut(s, "=")
	if !ok || k == "" {
		return false
	}
	for _, r := range k {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// appID gera o ID estável do item a partir da origem (caminho do .desktop ou .lnk).
func appID(source string) string {
	h := sha256.Sum256([]byte(strings.ToLower(source)))
	return "app:" + hex.EncodeToString(h[:6])
}

// scanDesktopDirs lê os .desktop dos diretórios, sem repetir IDs de arquivo (o primeiro diretório vence).
func scanDesktopDirs(dirs []string) []AppEntry {
	seen := map[string]bool{}
	var out []AppEntry
	for _, d := range dirs {
		out = append(out, scanDesktopDir(d, seen)...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func scanDesktopDir(dir string, seen map[string]bool) []AppEntry {
	files, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
	var out []AppEntry
	for _, f := range files {
		base := filepath.Base(f)
		if seen[base] {
			continue
		}
		seen[base] = true
		if e, ok := desktopToApp(f); ok {
			out = append(out, e)
		}
	}
	return out
}

func desktopToApp(path string) (AppEntry, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return AppEntry{}, false
	}
	d, ok := parseDesktop(string(data))
	if !ok || d.Hidden {
		return AppEntry{}, false
	}
	argv, env := parseDesktopExec(d.Exec)
	if len(argv) == 0 {
		return AppEntry{}, false
	}
	entry := newAppEntry(appID(filepath.Base(path)), d.Name, argv, env)
	entry.IconName = d.Icon
	return entry, true
}
