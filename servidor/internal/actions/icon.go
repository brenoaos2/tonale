package actions

import (
	"bytes"
	"image"
	"image/png"
)

// iconSize é o lado, em pixels, do ícone pedido ao sistema.
const iconSize = 96

// Icon devolve o PNG do app do catálogo (nil se não houver). O resultado fica
// em cache: extrair de novo a cada pedido custaria disco à toa.
func (c *AppCatalog) Icon(item string) []byte {
	e, ok := c.Lookup(item)
	if !ok || c.load == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if b, seen := c.icons[item]; seen {
		return b
	}
	if c.icons == nil {
		c.icons = map[string][]byte{}
	}
	c.icons[item] = c.load(e)
	return c.icons[item]
}

// SetIconLoader define como ler o ícone de um app neste sistema.
func (c *AppCatalog) SetIconLoader(load func(AppEntry) []byte) { c.load = load }

// Icon devolve o ícone da ação do aparelho: do app, do app do volume ou do
// site da URL.
func (s *Service) Icon(deviceID, id string) []byte {
	a, ok := s.reg.Get(id)
	if !ok || a.Device != deviceID || !a.Approved {
		return nil
	}
	switch a.Kind {
	case KindApp:
		return load(s.icons, a.Item)
	case KindAppVolume:
		return load(s.icons, a.Params[paramApp])
	case KindURL:
		return load(s.sites, a.Params[paramURL])
	}
	return nil
}

func load(from func(string) []byte, key string) []byte {
	if from == nil {
		return nil
	}
	return from(key)
}

// SetFavicons liga o serviço à fonte de ícones de sites.
func (s *Service) SetFavicons(sites func(url string) []byte) { s.sites = sites }

// SetRefresh define o que descartar depois de executar uma ação.
func (s *Service) SetRefresh(f func()) { s.refresh = f }

// SetIcons liga o serviço à fonte de ícones do catálogo de apps.
func (s *Service) SetIcons(icons func(item string) []byte) { s.icons = icons }

// bgraToPNG monta o PNG a partir dos pixels BGRA de cima para baixo. Ícones
// antigos vêm sem alfa: aí a máscara (branco = transparente) decide.
func bgraToPNG(color, mask []byte, w, h int) []byte {
	if w <= 0 || h <= 0 || len(color) < w*h*4 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	alpha := hasAlpha(color[:w*h*4])
	for i := 0; i < w*h*4; i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = color[i+2], color[i+1], color[i]
		img.Pix[i+3] = color[i+3]
		if !alpha {
			img.Pix[i+3] = maskAlpha(mask, i)
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return nil
	}
	return buf.Bytes()
}

func hasAlpha(bgra []byte) bool {
	for i := 3; i < len(bgra); i += 4 {
		if bgra[i] != 0 {
			return true
		}
	}
	return false
}

func maskAlpha(mask []byte, i int) byte {
	if i < len(mask) && mask[i] != 0 {
		return 0
	}
	return 0xFF
}
