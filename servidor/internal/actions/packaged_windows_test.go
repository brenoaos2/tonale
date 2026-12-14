package actions

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

// Só roda num Windows real: lista os apps empacotados, confere os ícones e a
// identidade do próprio processo. Não abre nada.
func TestPackagedAppsOnWindows(t *testing.T) {
	apps := scanPackagedApps()
	if len(apps) == 0 {
		t.Fatal("nenhum app empacotado")
	}
	with := 0
	for _, a := range apps {
		b := packagedIcon(a.AUMID)
		if b == nil {
			t.Logf("sem ícone: %s (%s)", a.Name, a.AUMID)
			continue
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		with++
		t.Logf("%s | %dx%d %d bytes | %s", a.Name, img.Bounds().Dx(), img.Bounds().Dy(), len(b), a.AUMID)
		if dir := os.Getenv("PAINELPC_ICONS"); dir != "" {
			_ = os.WriteFile(dir+`\`+a.ID[4:]+".png", b, 0o600)
		}
	}
	t.Logf("empacotados: %d, com ícone: %d", len(apps), with)
	running := map[string]bool{}
	procs, err := GopsutilProcs{}.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range procs {
		if p.AUMID != "" && !running[p.AUMID] {
			running[p.AUMID] = true
			t.Logf("rodando: %s (%s)", p.AUMID, p.Name)
		}
	}
}
