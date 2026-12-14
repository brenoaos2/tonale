package actions

import (
	"io"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

const (
	maxFaviconBytes = 256 << 10
	faviconTimeout  = 3 * time.Second
)

// faviconPaths em ordem de preferência: o da Apple costuma ser PNG grande.
var faviconPaths = []string{"/apple-touch-icon.png", "/favicon.ico"}

var faviconTypes = []string{"image/png", "image/x-icon", "image/jpeg", "image/gif", "image/webp"}

// Favicons baixa e guarda o ícone de cada site. Só recebe URLs de ações já
// aprovadas no PC.
type Favicons struct {
	mu    sync.Mutex
	cache map[string][]byte
}

// Get devolve a imagem do site da URL, ou nil se não achar.
func (f *Favicons) Get(raw string) []byte {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil
	}
	origin := u.Scheme + "://" + u.Host
	f.mu.Lock()
	cached, ok := f.cache[origin]
	f.mu.Unlock()
	if ok {
		return cached
	}
	for _, p := range faviconPaths {
		if b := fetchImage(origin + p); b != nil {
			f.keep(origin, b)
			return b
		}
	}
	return nil
}

func (f *Favicons) keep(origin string, b []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cache == nil {
		f.cache = map[string][]byte{}
	}
	f.cache[origin] = b
}

// fetchImage baixa uma imagem pequena; nil em qualquer outro caso.
func fetchImage(src string) []byte {
	client := http.Client{Timeout: faviconTimeout}
	res, err := client.Get(src)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxFaviconBytes+1))
	if err != nil || res.StatusCode != http.StatusOK || len(b) > maxFaviconBytes {
		return nil
	}
	if !slices.Contains(faviconTypes, http.DetectContentType(b)) {
		return nil
	}
	return b
}
