package actions

import (
	"sync"
	"time"
)

// CachedAudio lê o volume e o mudo do padrão uma vez por ciclo, para todos os
// botões; qualquer ajuste descarta o que foi lido.
type CachedAudio struct {
	AudioBackend

	mu    sync.Mutex
	avail cached[bool]
	vol   cached[float64]
	muted cached[bool]
}

type cached[T any] struct {
	v   T
	err error
	at  time.Time
}

func (c *cached[T]) get(mu *sync.Mutex, read func() (T, error)) (T, error) {
	mu.Lock()
	defer mu.Unlock()
	if c.at.IsZero() || time.Since(c.at) >= ProcsTTL {
		c.v, c.err = read()
		c.at = time.Now()
	}
	return c.v, c.err
}

// Available implementa AudioBackend.
func (c *CachedAudio) Available() bool {
	ok, _ := c.avail.get(&c.mu, func() (bool, error) { return c.AudioBackend.Available(), nil })
	return ok
}

// Volume implementa AudioBackend.
func (c *CachedAudio) Volume() (float64, error) { return c.vol.get(&c.mu, c.AudioBackend.Volume) }

// Muted implementa AudioBackend.
func (c *CachedAudio) Muted() (bool, error) { return c.muted.get(&c.mu, c.AudioBackend.Muted) }

// SetVolume implementa AudioBackend.
func (c *CachedAudio) SetVolume(v float64) error {
	defer c.Reset()
	return c.AudioBackend.SetVolume(v)
}

// SetMuted implementa AudioBackend.
func (c *CachedAudio) SetMuted(m bool) error {
	defer c.Reset()
	return c.AudioBackend.SetMuted(m)
}

// Reset descarta as leituras.
func (c *CachedAudio) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.avail.at, c.vol.at, c.muted.at = time.Time{}, time.Time{}, time.Time{}
}
