package actions

import (
	"os"
	"path/filepath"
	"strings"
)

// maxIconBytes evita mandar um arquivo enorme ao celular.
const maxIconBytes = 256 * 1024

var iconDirs = []string{
	"/usr/share/icons/hicolor/96x96/apps",
	"/usr/share/icons/hicolor/128x128/apps",
	"/usr/share/icons/hicolor/64x64/apps",
	"/usr/share/icons/hicolor/48x48/apps",
	"/usr/share/pixmaps",
}

// loadAppIcon usa o Icon= do .desktop: caminho PNG ou nome no tema hicolor.
// SVG fica de fora (o app do celular só desenha bitmap).
func loadAppIcon(e AppEntry) []byte {
	return findIcon(e.IconName, iconDirs)
}

func findIcon(name string, dirs []string) []byte {
	if filepath.IsAbs(name) {
		return readPNG(name)
	}
	if name == "" || strings.ContainsRune(name, filepath.Separator) {
		return nil
	}
	for _, d := range dirs {
		if b := readPNG(filepath.Join(d, name+".png")); b != nil {
			return b
		}
	}
	return nil
}

func readPNG(path string) []byte {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxIconBytes {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(b), "\x89PNG") {
		return nil
	}
	return b
}
