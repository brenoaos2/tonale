package app

import (
	"os"

	"painelpc/servidor/internal/admin"
	"painelpc/servidor/internal/clock"
	"painelpc/servidor/internal/metrics"
	"painelpc/servidor/internal/transport"
)

// Options configura a montagem. Campos de teste (Platform, Collectors, Announcer) têm padrão real.
type Options struct {
	DataDir   string
	Port      int    // porta TLS do transporte (0 = aleatória; só testes)
	AdminPort int    // porta HTTP do admin em 127.0.0.1 (0 = aleatória; só testes)
	LANIP     string // override do IP de LAN; vazio = interface principal
	APKPath   string // vazio = ResolveAPKPath()
	Host      string // nome mostrado ao celular; vazio = hostname

	Platform   *Platform
	Collectors []metrics.Collector // nil = sistema + NVIDIA
	Announcer  transport.Announcer // nil = mDNS real (falha de mDNS não derruba o servidor)
	Clock      clock.Clock         // nil = relógio real
}

func (o *Options) fill() error {
	if o.DataDir == "" {
		d, err := DataDir()
		if err != nil {
			return err
		}
		o.DataDir = d
	}
	if o.Host == "" {
		if h, err := os.Hostname(); err == nil {
			o.Host = h
		} else {
			o.Host = "painel-pc"
		}
	}
	if o.APKPath == "" {
		o.APKPath = ResolveAPKPath()
	}
	if o.Clock == nil {
		o.Clock = clock.Real{}
	}
	if o.Platform == nil {
		p := SystemPlatform()
		o.Platform = &p
	}
	if o.LANIP == "" {
		o.LANIP = os.Getenv(EnvLANIP)
	}
	return nil
}

// interfacesWith devolve a lista de interfaces com o IP de override (se houver) na frente.
func interfacesWith(override string) func() ([]admin.Iface, error) {
	return func() ([]admin.Iface, error) {
		list, err := admin.ListInterfaces()
		if override == "" {
			return list, err
		}
		out := []admin.Iface{{Name: "override", IP: override}}
		for _, i := range list {
			if i.IP != override {
				out = append(out, i)
			}
		}
		return out, nil
	}
}
