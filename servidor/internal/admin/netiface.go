package admin

import (
	"net"
	"sort"
	"strings"
)

// Iface é um endereço IPv4 de LAN candidato para o QR.
type Iface struct {
	Name    string `json:"name"`
	IP      string `json:"ip"`
	Virtual bool   `json:"virtual"` // VPN, Docker, WSL, Hyper-V: provável que o celular não alcance
}

var virtualHints = []string{"vethernet", "wsl", "docker", "br-", "veth", "virbr", "tun", "tap", "tailscale", "zt", "vmnet", "vbox", "hyper-v", "utun"}

func isVirtualName(n string) bool {
	n = strings.ToLower(n)
	for _, h := range virtualHints {
		if strings.Contains(n, h) {
			return true
		}
	}
	return false
}

// ListInterfaces lista IPv4 não loopback das interfaces ativas, com as
// físicas e privadas primeiro.
func ListInterfaces() ([]Iface, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []Iface
	for _, ni := range ifs {
		if ni.Flags&net.FlagUp == 0 || ni.Flags&net.FlagLoopback != 0 {
			continue
		}
		out = append(out, ifaceAddrs(ni)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out, nil
}

func ifaceAddrs(ni net.Interface) []Iface {
	addrs, err := ni.Addrs()
	if err != nil {
		return nil
	}
	var out []Iface
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.To4() == nil || ipn.IP.IsLinkLocalUnicast() {
			continue
		}
		out = append(out, Iface{Name: ni.Name, IP: ipn.IP.String(), Virtual: isVirtualName(ni.Name)})
	}
	return out
}

func rank(i Iface) int {
	r := 0
	if i.Virtual {
		r += 2
	}
	if !net.ParseIP(i.IP).IsPrivate() {
		r++
	}
	return r
}
