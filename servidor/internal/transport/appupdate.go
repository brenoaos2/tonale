package transport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
)

// Rotas HTTPS do app, na mesma porta do WebSocket. São estáveis entre versões
// do protocolo: é por elas que um app antigo se atualiza.
const (
	pathAppInfo = "/app/info"
	pathAppAPK  = "/app/apk"
)

// appInfo descreve o APK disponível e os dados para ligar o PC pela rede.
type appInfo struct {
	Build     int64  `json:"build"` // 0 = sem APK para oferecer
	SHA256    string `json:"sha256,omitempty"`
	Size      int64  `json:"size,omitempty"`
	MAC       string `json:"mac,omitempty"`
	Broadcast string `json:"broadcast,omitempty"`
}

// serveApp atende as rotas do app; falso se o caminho é outro.
func (s *Server) serveApp(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != pathAppInfo && r.URL.Path != pathAppAPK && r.URL.Path != pathSpeed {
		return false
	}
	cred, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if _, err := s.deps.Pairing.Authenticate(cred); cred == "" || err != nil {
		http.Error(w, "não autorizado", http.StatusUnauthorized)
		return true
	}
	if r.URL.Path == pathSpeed {
		s.serveSpeed(w, r)
		return true
	}
	if r.URL.Path == pathAppAPK {
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
		http.ServeFile(w, r, s.cfg.APKPath)
		return true
	}
	info := readAPK(s.cfg.APKPath)
	if addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		info.MAC, info.Broadcast = wakeInfo(addr)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(info)
	return true
}

// readAPK lê o número de build do arquivo ao lado (`<apk>.json`) e calcula o
// resumo do APK. Sem qualquer um dos dois, Build fica 0.
func readAPK(path string) appInfo {
	var info appInfo
	meta, err := os.ReadFile(path + ".json")
	if err != nil || json.Unmarshal(meta, &info) != nil || info.Build <= 0 {
		return appInfo{}
	}
	f, err := os.Open(path)
	if err != nil {
		return appInfo{}
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return appInfo{}
	}
	return appInfo{Build: info.Build, SHA256: hex.EncodeToString(h.Sum(nil)), Size: n}
}

// wakeInfo devolve MAC e broadcast da interface por onde o celular chegou.
func wakeInfo(local net.Addr) (string, string) {
	tcp, ok := local.(*net.TCPAddr)
	if !ok {
		return "", ""
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", ""
	}
	for _, i := range ifaces {
		addrs, err := i.Addrs()
		if err != nil || len(i.HardwareAddr) != 6 {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(tcp.IP) {
				return i.HardwareAddr.String(), broadcastOf(n)
			}
		}
	}
	return "", ""
}

func broadcastOf(n *net.IPNet) string {
	ip := n.IP.To4()
	if ip == nil || len(n.Mask) < 4 {
		return ""
	}
	mask := n.Mask[len(n.Mask)-4:]
	out := make(net.IP, 4)
	for i := range out {
		out[i] = ip[i] | ^mask[i]
	}
	return out.String()
}
