package actions

import (
	"bytes"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"
	"time"
)

func TestBgraToPNGUsesAlphaOrMask(t *testing.T) {
	at := func(px, mask []byte, x int) color.NRGBA {
		img, err := png.Decode(bytes.NewReader(bgraToPNG(px, mask, 2, 1)))
		if err != nil {
			t.Fatal(err)
		}
		return color.NRGBAModel.Convert(img.At(x, 0)).(color.NRGBA)
	}
	withAlpha := []byte{10, 20, 30, 255, 1, 2, 3, 0}
	if got := at(withAlpha, nil, 0); got != (color.NRGBA{30, 20, 10, 255}) {
		t.Fatalf("BGRA deveria virar RGBA: %v", got)
	}
	noAlpha := []byte{10, 20, 30, 0, 10, 20, 30, 0}
	mask := []byte{0, 0, 0, 0, 255, 255, 255, 0}
	if at(noAlpha, mask, 0).A != 255 || at(noAlpha, mask, 1).A != 0 {
		t.Fatal("sem alfa, a máscara decide")
	}
	if bgraToPNG(nil, nil, 2, 1) != nil {
		t.Fatal("dados curtos")
	}
}

func TestIconOnlyForOwnApprovedAppActions(t *testing.T) {
	cat := NewAppCatalog(func() []AppEntry { return []AppEntry{{ID: "app:1", Name: "X"}} }, time.Hour)
	loads := 0
	cat.SetIconLoader(func(AppEntry) []byte { loads++; return []byte("png") })
	reg, err := NewFileRegistry(filepath.Join(t.TempDir(), "a.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []Action{
		{ID: "app", Kind: KindApp, Item: "app:1", Device: "d1", Approved: true},
		{ID: "vol", Kind: KindAppVolume, Params: map[string]string{paramApp: "app:1"}, Device: "d1", Approved: true},
		{ID: "url", Kind: KindURL, Device: "d1", Approved: true},
	} {
		if err := reg.Put(a); err != nil {
			t.Fatal(err)
		}
	}
	s := &Service{reg: reg}
	s.SetIcons(cat.Icon)
	if string(s.Icon("d1", "app")) != "png" || string(s.Icon("d1", "vol")) != "png" {
		t.Fatal("app e volume do app têm ícone")
	}
	if s.Icon("d2", "app") != nil || s.Icon("d1", "url") != nil || s.Icon("d1", "nope") != nil {
		t.Fatal("só ações de app do próprio aparelho")
	}
	if loads != 1 {
		t.Fatalf("deveria usar o cache: %d", loads)
	}
}
