package actions

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"

	"painelpc/servidor/internal/protocol"
)

// Atalhos salvos são criados no computador (página de administração) e
// aparecem no catálogo do app. Como o conteúdo nasce no PC, o botão já vem
// aprovado e o app continua enviando apenas um ID.

const (
	presetPrefix = "preset:"
	maxPresets   = 100
)

// ErrPresetLimit indica que não cabem mais atalhos salvos.
var ErrPresetLimit = errors.New("limite de atalhos salvos atingido")

// Preset é um atalho salvo. Value é a combinação de teclas, o endereço ou o
// argv em JSON, conforme o Kind.
type Preset struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func (p Preset) params() map[string]string {
	key := map[string]string{KindHotkey: paramKeys, KindURL: paramURL, KindExec: paramCmd}[p.Kind]
	return map[string]string{key: p.Value}
}

func (p Preset) item() protocol.CatalogItem {
	icon := map[string]string{KindHotkey: "keyboard", KindURL: "link", KindExec: "terminal"}[p.Kind]
	return protocol.CatalogItem{Item: presetPrefix + p.ID, Label: p.Name, Kind: p.Kind, Icon: icon, Available: true}
}

func (p Preset) validate() error {
	if p.Name == "" || !validText(p.Name, maxNameLen) || !validText(p.Value, maxValueLen) {
		return ErrInvalid
	}
	var err error
	switch p.Kind {
	case KindHotkey:
		_, err = ParseHotkey(p.Value)
	case KindURL:
		_, err = ValidateURL(p.Value)
	case KindExec:
		_, err = ParseExecArgv(p.Value)
	default:
		return ErrInvalid
	}
	return err
}

// Presets guarda os atalhos salvos em um arquivo.
type Presets struct {
	mu   sync.Mutex
	path string
	list []Preset
}

// OpenPresets carrega o arquivo, se houver.
func OpenPresets(path string) (*Presets, error) {
	p := &Presets{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	return p, json.Unmarshal(b, &p.list)
}

// List devolve uma cópia; um Presets nulo não tem atalhos.
func (p *Presets) List() []Preset {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.list)
}

func (p *Presets) find(item string) (Preset, bool) {
	id, ok := strings.CutPrefix(item, presetPrefix)
	if !ok {
		return Preset{}, false
	}
	for _, x := range p.List() {
		if x.ID == id {
			return x, true
		}
	}
	return Preset{}, false
}

// Add valida e grava um atalho novo.
func (p *Presets) Add(n Preset) error {
	n.ID, n.Name = randomID(), strings.TrimSpace(n.Name)
	if err := n.validate(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.list) >= maxPresets {
		return ErrPresetLimit
	}
	return p.saveLocked(append(slices.Clone(p.list), n))
}

// Delete remove o atalho; os botões criados a partir dele param de funcionar.
func (p *Presets) Delete(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := slices.DeleteFunc(slices.Clone(p.list), func(x Preset) bool { return x.ID == id })
	if len(next) == len(p.list) {
		return ErrNotFound
	}
	return p.saveLocked(next)
}

func (p *Presets) saveLocked(next []Preset) error {
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(p.path, b); err != nil {
		return err
	}
	p.list = next
	return nil
}

// SetPresets liga os atalhos salvos ao catálogo.
func (s *Service) SetPresets(p *Presets) { s.presets = p }

func (s *Service) presetItems() []protocol.CatalogItem {
	var out []protocol.CatalogItem
	for _, p := range s.presets.List() {
		out = append(out, p.item())
	}
	return out
}

// createPreset copia o conteúdo do atalho para a ação, já aprovada. Do app só
// vale o nome do botão.
func (s *Service) createPreset(deviceID string, p Preset, client map[string]string) (string, bool, error) {
	params := p.params()
	if n, ok := client[paramName]; ok {
		params[paramName] = n
	}
	return s.store(Action{ID: s.newID(), Kind: p.Kind, Item: presetPrefix + p.ID, Device: deviceID, Params: params, Approved: true})
}

// blocked diz por que a ação não pode rodar agora; vazio se pode. O comando
// livre desligado não vale para atalhos salvos, que o próprio PC criou.
func (s *Service) blocked(a Action) string {
	if strings.HasPrefix(a.Item, presetPrefix) {
		if _, ok := s.presets.find(a.Item); !ok {
			return "atalho removido no PC"
		}
		return ""
	}
	if a.Kind == KindExec && !s.appr.AllowFree() {
		return "comando livre desligado"
	}
	return ""
}

// Presets devolve os atalhos salvos (página de administração).
func (s *Service) Presets() *Presets { return s.presets }
