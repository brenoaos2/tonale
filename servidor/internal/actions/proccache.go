package actions

import (
	"sync"
	"time"
)

// ProcsTTL cobre um ciclo inteiro da consulta de estado.
const ProcsTTL = 500 * time.Millisecond

// CachedProcs reaproveita a mesma listagem entre os botões de um ciclo. Só
// serve para ler estado: agir sobre um processo exige listagem nova.
type CachedProcs struct {
	Inner ProcessLister

	mu   sync.Mutex
	list []Proc
	at   time.Time
}

// List implementa ProcessLister.
func (c *CachedProcs) List() ([]Proc, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < ProcsTTL {
		return c.list, nil
	}
	list, err := c.Inner.List()
	if err != nil {
		return nil, err
	}
	c.list, c.at = list, time.Now()
	return list, nil
}

// Reset descarta a listagem (algo acabou de abrir ou fechar).
func (c *CachedProcs) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = time.Time{}
}
