package app

import (
	"os"
	"path/filepath"
	"strconv"

	"painelpc/servidor/internal/apkserve"
	"painelpc/servidor/internal/pairing"
)

// Portas padrão (fixas, para o firewall e o encaminhamento do WSL2).
const (
	DefaultPort      = 47821
	DefaultAdminPort = 47822

	EnvPort      = "PAINELPC_PORT"
	EnvAdminPort = "PAINELPC_ADMIN_PORT"
	EnvLANIP     = "PAINELPC_LAN_IP"
	EnvAPKPath   = "PAINELPC_APK_PATH"
	EnvDataDir   = "PAINELPC_DATA_DIR"

	secretFile = "admin-token" // mesmo nome de admin.SessionTokenFile
	lockFile   = "painel-pc.lock"
	actionsDB  = "actions.json"
)

// EnvInt lê um inteiro de porta do ambiente; def se ausente ou inválido.
func EnvInt(name string, def int) int {
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil || n < 1 || n > 65535 {
		return def
	}
	return n
}

// DataDir devolve o diretório de dados: PAINELPC_DATA_DIR ou os.UserConfigDir()/painel-pc.
func DataDir() (string, error) {
	if d := os.Getenv(EnvDataDir); d != "" {
		return d, nil
	}
	return pairing.DefaultDir()
}

// SecretPath é o arquivo do segredo de bootstrap do admin dentro de dir.
func SecretPath(dir string) string { return filepath.Join(dir, secretFile) }

// ResolveAPKPath escolhe o APK: PAINELPC_APK_PATH, <dir do binário>/painel-pc.apk,
// ou o APK do build Flutter relativo à raiz do repo (subindo a partir do binário e do cwd).
// Vazio se nada existir (o apkserve então avisa que falta o APK).
func ResolveAPKPath() string {
	if p := os.Getenv(EnvAPKPath); p != "" {
		return p
	}
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
		if p := filepath.Join(exeDir, apkserve.FileName); isFile(p) {
			return p
		}
	}
	cwd, _ := os.Getwd()
	for _, start := range []string{exeDir, cwd} {
		if p := findUp(start, apkserve.DefaultPath, 6); p != "" {
			return p
		}
	}
	return ""
}

func findUp(start, rel string, depth int) string {
	dir := start
	for i := 0; i < depth && dir != "" && dir != filepath.Dir(dir); i++ {
		if p := filepath.Join(dir, rel); isFile(p) {
			return p
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
