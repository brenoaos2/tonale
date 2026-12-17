package pairing

import (
	"errors"
	"strings"
)

// ErrUnknownDevice indica um aparelho que não está pareado.
var ErrUnknownDevice = errors.New("aparelho não encontrado")

// Label é o nome mostrado: o dado no PC ou, sem ele, o informado pelo app.
func (d Device) Label() string {
	if d.Alias != "" {
		return d.Alias
	}
	return d.Name
}

// Rename dá ao aparelho um nome no PC; vazio volta ao nome do app. O Name fica
// intacto, pois é ele que liga um novo pareamento ao anterior.
func (p *Pairing) Rename(deviceID, alias string) error {
	alias = strings.TrimSpace(alias)
	if r := []rune(alias); len(r) > maxName {
		alias = string(r[:maxName])
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.devices {
		if p.devices[i].ID != deviceID || p.devices[i].Revoked {
			continue
		}
		old := p.devices[i].Alias
		p.devices[i].Alias = alias
		if err := p.saveLocked(); err != nil {
			p.devices[i].Alias = old
			return err
		}
		return nil
	}
	return ErrUnknownDevice
}

// aliasFor devolve (com p.mu preso) o apelido do pareamento anterior de mesmo
// nome, para parear de novo não perder o nome dado.
func (p *Pairing) aliasFor(name string) string {
	alias := ""
	for _, d := range p.devices {
		if d.Revoked && d.Name == name {
			alias = d.Alias
		}
	}
	return alias
}
