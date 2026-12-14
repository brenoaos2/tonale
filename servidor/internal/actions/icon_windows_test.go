package actions

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Só roda num Windows real: extrai o ícone de um programa do sistema e conta
// quantos apps do menu Iniciar têm ícone.
func TestLoadAppIconOnWindows(t *testing.T) {
	exe := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	img, err := png.Decode(bytes.NewReader(loadAppIcon(AppEntry{Argv: []string{exe}})))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != iconSize {
		t.Fatalf("lado = %d", img.Bounds().Dx())
	}
	apps := scanStartMenu(startMenuDirs())
	with := 0
	for _, a := range apps {
		if loadAppIcon(a) != nil {
			with++
		}
	}
	t.Logf("apps no menu Iniciar: %d, com ícone: %d", len(apps), with)
}
