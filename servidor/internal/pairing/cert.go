// Package pairing cuida do certificado TLS, do token de pareamento e das
// credenciais por aparelho.
package pairing

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// CertValidity é a validade do certificado autoassinado. O app ignora a
// validade quando a impressão digital bate.
const CertValidity = 10 * 365 * 24 * time.Hour

const (
	certFile = "cert.pem"
	keyFile  = "key.pem"
	dirMode  = 0o700
	fileMode = 0o600
)

// DefaultDir devolve a pasta de dados no perfil do usuário (no Windows,
// %AppData%, que já é restrita ao usuário pela ACL do perfil).
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "painel-pc"), nil
}

// Fingerprint é o SHA-256 em hex minúsculo do certificado DER completo.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// LoadOrCreateCert gera o certificado uma vez e o reusa nas próximas.
func LoadOrCreateCert(dir string) (tls.Certificate, string, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return tls.Certificate{}, "", err
	}
	certPath, keyPath := filepath.Join(dir, certFile), filepath.Join(dir, keyFile)
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err == nil {
		return cert, Fingerprint(cert.Certificate[0]), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return tls.Certificate{}, "", fmt.Errorf("certificado existente inválido: %w", err)
	}
	warnIfHalfPresent(certPath, keyPath)
	return createCert(certPath, keyPath)
}

// warnIfHalfPresent avisa quando só um dos arquivos existe: o certificado
// será regenerado e os pareamentos antigos deixam de valer.
func warnIfHalfPresent(certPath, keyPath string) {
	_, errC := os.Stat(certPath)
	_, errK := os.Stat(keyPath)
	if (errC == nil) != (errK == nil) {
		log.Printf("pairing: %s e %s incompletos; regenerando o certificado (aparelhos pareados precisarão parear de novo)", certFile, keyFile)
	}
}

func createCert(certPath, keyPath string) (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "painel-pc"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(CertValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"painel-pc", "localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	if err := writeFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})); err != nil {
		return tls.Certificate{}, "", err
	}
	if err := writeFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		return tls.Certificate{}, "", err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, Fingerprint(der), nil
}

// writeFile grava de forma atômica, criando o arquivo já com 0600.
func writeFile(path string, data []byte) error {
	tmp := path + ".tmp"
	_ = os.Remove(tmp) // um .tmp antigo poderia ter modo frouxo
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
