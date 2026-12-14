package transport

import "github.com/grandcat/zeroconf"

// ServiceType é o tipo mDNS anunciado.
const ServiceType = "_painelpc._tcp"

// ZeroconfAnnouncer anuncia via mDNS com grandcat/zeroconf.
type ZeroconfAnnouncer struct{}

// Announce registra o serviço e devolve a função que o retira.
func (ZeroconfAnnouncer) Announce(name string, port int) (func(), error) {
	srv, err := zeroconf.Register(name, ServiceType, "local.", port, []string{"v=1"}, nil)
	if err != nil {
		return nil, err
	}
	return srv.Shutdown, nil
}
