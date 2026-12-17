package transport

import (
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"
)

// ServiceType é o tipo mDNS anunciado.
const ServiceType = "_painelpc._tcp"

const addrCheckInterval = 10 * time.Second

// ZeroconfAnnouncer anuncia via mDNS com grandcat/zeroconf.
type ZeroconfAnnouncer struct{}

// Announce registra o serviço e devolve a função que o retira. A biblioteca
// grava os IPs só no registro, então ele é refeito quando o IP do PC muda.
func (ZeroconfAnnouncer) Announce(name string, port int) (func(), error) {
	register := func() (func(), error) {
		srv, err := zeroconf.Register(name, ServiceType, "local.", port, []string{"v=1"}, nil)
		if err != nil {
			return nil, err
		}
		return srv.Shutdown, nil
	}
	return keepAnnounced(register, localIPv4, addrCheckInterval), nil
}

type announcement struct {
	register func() (func(), error)
	addrs    func() string
	current  func() // nil = sem registro
	seen     string
}

// refresh refaz o registro se os endereços mudaram ou se o último falhou.
func (a *announcement) refresh() {
	now := a.addrs()
	if a.current != nil && now == a.seen {
		return
	}
	a.stop()
	stop, err := a.register()
	if err != nil {
		slog.Warn("anúncio mDNS falhou; tentando de novo", "cause", err)
		return
	}
	a.current, a.seen = stop, now
}

func (a *announcement) stop() {
	if a.current != nil {
		a.current()
		a.current = nil
	}
}

func keepAnnounced(register func() (func(), error), addrs func() string, every time.Duration) func() {
	a := &announcement{register: register, addrs: addrs}
	a.refresh()
	quit, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-quit:
				a.stop()
				return
			case <-tick.C:
				a.refresh()
			}
		}
	}()
	return sync.OnceFunc(func() { close(quit); <-done })
}

// localIPv4 resume os IPv4 da máquina, para notar quando mudam.
func localIPv4() string {
	list, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	var out []string
	for _, a := range list {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			out = append(out, n.IP.String())
		}
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}
