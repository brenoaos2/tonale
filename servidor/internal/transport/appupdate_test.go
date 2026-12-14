package transport

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestReadAPKNeedsBuildNumberAndFile(t *testing.T) {
	apk := filepath.Join(t.TempDir(), "a.apk")
	if got := readAPK(apk); got.Build != 0 {
		t.Fatalf("sem arquivos: %+v", got)
	}
	os.WriteFile(apk, []byte("apk"), 0o600)
	os.WriteFile(apk+".json", []byte(`{"build":42}`), 0o600)
	got := readAPK(apk)
	if got.Build != 42 || got.Size != 3 || len(got.SHA256) != 64 {
		t.Fatalf("got %+v", got)
	}
}

func TestBroadcastOf(t *testing.T) {
	_, n, _ := net.ParseCIDR("192.168.1.37/24")
	n.IP = net.ParseIP("192.168.1.37")
	if got := broadcastOf(n); got != "192.168.1.255" {
		t.Fatalf("got %s", got)
	}
}
