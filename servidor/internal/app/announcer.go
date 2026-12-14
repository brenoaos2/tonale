package app

import (
	"log"

	"painelpc/servidor/internal/transport"
)

// softAnnouncer não deixa uma falha de mDNS (sem multicast, WSL2, VPN) derrubar o
// servidor: registra o aviso e segue sem anúncio (o QR continua funcionando).
type softAnnouncer struct{ inner transport.Announcer }

func (s softAnnouncer) Announce(name string, port int) (func(), error) {
	stop, err := s.inner.Announce(name, port)
	if err != nil {
		log.Printf("mDNS indisponível (%v); o pareamento por QR continua funcionando", err)
		return func() {}, nil
	}
	return stop, nil
}
