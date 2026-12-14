package actions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindIconByPathOrThemeName(t *testing.T) {
	dir := t.TempDir()
	png := filepath.Join(dir, "app.png")
	if err := os.WriteFile(png, []byte("\x89PNG..."), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "svg.png"), []byte("<svg/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if findIcon(png, nil) == nil || findIcon("app", []string{dir}) == nil {
		t.Fatal("caminho e nome deveriam achar")
	}
	for _, bad := range []string{"", "nope", "svg", "../app"} {
		if findIcon(bad, []string{dir}) != nil {
			t.Errorf("%q não deveria achar", bad)
		}
	}
}
