package pairing

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"painelpc/servidor/internal/clock"
)

var (
	// ErrBadToken: token desconhecido, já usado ou substituído.
	ErrBadToken = errors.New("pairing: token inválido")
	// ErrTokenExpired: token expirou.
	ErrTokenExpired = errors.New("pairing: token expirado")
	// ErrBadCred: credencial desconhecida.
	ErrBadCred = errors.New("pairing: credencial inválida")
	// ErrRevoked: aparelho revogado.
	ErrRevoked = errors.New("pairing: aparelho revogado")
)

const (
	devicesFile = "devices.json"
	secretBytes = 16 // token: 128 bits
	credBytes   = 32
	maxName     = 64
)

// Device é um aparelho pareado.
type Device struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CredHash  string    `json:"credHash"`
	CreatedAt time.Time `json:"createdAt"`
	Revoked   bool      `json:"revoked"`
	Alias     string    `json:"alias,omitempty"` // nome dado no PC
}

type pendingToken struct {
	hash    [sha256.Size]byte
	expires time.Time
}

// Pairing guarda o token ativo (só hash) e os aparelhos (credencial só como hash).
type Pairing struct {
	clk  clock.Clock
	path string

	mu       sync.Mutex
	tok      *pendingToken
	devices  []Device
	onRevoke []func(deviceID string)
}

// New carrega os aparelhos de dir (se houver).
func New(dir string, clk clock.Clock) (*Pairing, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, err
	}
	p := &Pairing{clk: clk, path: filepath.Join(dir, devicesFile)}
	b, err := os.ReadFile(p.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return p, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(b, &p.devices); err != nil {
		return nil, fmt.Errorf("devices.json inválido: %w", err)
	}
	return p, nil
}

func randHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashOf(s string) [sha256.Size]byte { return sha256.Sum256([]byte(s)) }

// NewToken gera um token de uso único; o anterior deixa de valer.
func (p *Pairing) NewToken(ttl time.Duration) string {
	tok, err := randHex(secretBytes)
	if err != nil {
		panic("pairing: sem entropia: " + err.Error())
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tok = &pendingToken{hash: hashOf(tok), expires: p.clk.Now().Add(ttl)}
	return tok
}

// consume valida e queima o token, de forma atômica (mu preso).
func (p *Pairing) consume(token string) error {
	t := p.tok
	if t == nil {
		return ErrBadToken
	}
	h := hashOf(token)
	if subtle.ConstantTimeCompare(h[:], t.hash[:]) != 1 {
		return ErrBadToken
	}
	p.tok = nil
	if !p.clk.Now().Before(t.expires) {
		return ErrTokenExpired
	}
	return nil
}

// Redeem troca o token por uma credencial do aparelho (uso único).
func (p *Pairing) Redeem(token, deviceName string) (string, error) {
	if len(deviceName) > maxName {
		deviceName = deviceName[:maxName]
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.consume(token); err != nil {
		return "", err
	}
	cred, err := randHex(credBytes)
	if err != nil {
		return "", err
	}
	id, err := randHex(8)
	if err != nil {
		return "", err
	}
	h := hashOf(cred)
	p.devices = append(p.devices, Device{
		ID: id, Name: deviceName, Alias: p.aliasFor(deviceName), CredHash: hex.EncodeToString(h[:]), CreatedAt: p.clk.Now(),
	})
	if err := p.saveLocked(); err != nil {
		p.devices = p.devices[:len(p.devices)-1]
		return "", err
	}
	return cred, nil
}

// Authenticate valida a credencial e devolve o ID do aparelho.
func (p *Pairing) Authenticate(cred string) (string, error) {
	h := hashOf(cred)
	p.mu.Lock()
	defer p.mu.Unlock()
	found := -1
	for i, d := range p.devices {
		stored, err := hex.DecodeString(d.CredHash)
		if err == nil && subtle.ConstantTimeCompare(h[:], stored) == 1 {
			found = i
		}
	}
	switch {
	case found < 0:
		return "", ErrBadCred
	case p.devices[found].Revoked:
		return "", ErrRevoked
	}
	return p.devices[found].ID, nil
}

// OnRevoke registra callback chamado em Revoke (fora do lock).
func (p *Pairing) OnRevoke(fn func(deviceID string)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onRevoke = append(p.onRevoke, fn)
}

// Revoke revoga o aparelho e avisa os ouvintes. A revogação vale em memória
// mesmo se a gravação falhar; nesse caso o erro é registrado e devolvido
// (ela se perderia após reiniciar o servidor).
func (p *Pairing) Revoke(deviceID string) error {
	p.mu.Lock()
	changed := false
	for i := range p.devices {
		if p.devices[i].ID == deviceID && !p.devices[i].Revoked {
			p.devices[i].Revoked = true
			changed = true
		}
	}
	var saveErr error
	if changed {
		saveErr = p.saveLocked()
	}
	cbs := append([]func(string){}, p.onRevoke...)
	p.mu.Unlock()
	if saveErr != nil {
		log.Printf("pairing: revogação de %s não foi gravada: %v", deviceID, saveErr)
	}
	for _, fn := range cbs {
		fn(deviceID)
	}
	return saveErr
}

// IsRevoked informa se o aparelho está revogado (ou é desconhecido).
func (p *Pairing) IsRevoked(deviceID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, d := range p.devices {
		if d.ID == deviceID {
			return d.Revoked
		}
	}
	return true
}

// Devices lista os aparelhos (cópia, sem o hash da credencial).
func (p *Pairing) Devices() []Device {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Device, len(p.devices))
	for i, d := range p.devices {
		d.CredHash = ""
		out[i] = d
	}
	return out
}

func (p *Pairing) saveLocked() error {
	b, err := json.MarshalIndent(p.devices, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(p.path, b)
}

// QRPayload monta a URL do QR de pareamento.
func QRPayload(host string, port int, token, fp string) string {
	q := url.Values{}
	q.Set("host", host)
	q.Set("port", strconv.Itoa(port))
	q.Set("tok", token)
	q.Set("fp", fp)
	return "painelpc://pair?" + q.Encode()
}
