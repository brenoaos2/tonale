package admin

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"os"
	"path/filepath"
)

const (
	sessionCookie = "painelpc_admin"
	tokenFileName = "admin-token"
)

// NewSessionToken gera um segredo aleatório de 128 bits (bootstrap, código ou sessão).
func NewSessionToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// SessionTokenFile é o caminho do arquivo do segredo de bootstrap (nunca vai à URL nem ao cookie), na pasta de config do usuário.
func SessionTokenFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "painel-pc", tokenFileName), nil
}

// WriteSessionToken grava o token em path com permissão 0600 (pasta 0700).
func WriteSessionToken(path, token string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(token), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ReadSessionToken lê o token gravado por WriteSessionToken.
func ReadSessionToken(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}

func tokenEqual(a, b string) bool {
	return len(a) > 0 && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
