package actions

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Registry guarda as ações.
type Registry interface {
	Put(Action) error
	Get(id string) (Action, bool)
	All() []Action
	Delete(id string) error
	// Reassign troca só o aparelho dono, mantendo definição e aprovação.
	Reassign(id, device string) error
}

// FileRegistry persiste em um arquivo JSON (0600, escrita atômica).
type FileRegistry struct {
	path string
	mu   sync.Mutex
	m    map[string]Action
}

type registryFile struct {
	Actions []Action `json:"actions"`
}

// NewFileRegistry abre (ou cria vazio) o registro em path.
func NewFileRegistry(path string) (*FileRegistry, error) {
	r := &FileRegistry{path: path, m: map[string]Action{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	var f registryFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	for _, a := range f.Actions {
		r.m[a.ID] = a
	}
	return r, nil
}

// Put grava a ação. Uma ação já aprovada não pode mudar Kind, Item, Device nem Params.
func (r *FileRegistry) Put(a Action) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, had := r.m[a.ID]
	if had && old.Approved && !sameDefinition(old, a) {
		return ErrImmutable
	}
	r.m[a.ID] = a.clone()
	if err := r.flush(); err != nil {
		if had {
			r.m[a.ID] = old
		} else {
			delete(r.m, a.ID)
		}
		return err
	}
	return nil
}

func sameDefinition(a, b Action) bool {
	return a.Kind == b.Kind && a.Item == b.Item && a.Device == b.Device && maps.Equal(a.Params, b.Params)
}

// Delete remove a ação (usado no descarte de rejeitadas).
func (r *FileRegistry) Delete(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, had := r.m[id]
	if !had {
		return nil
	}
	delete(r.m, id)
	if err := r.flush(); err != nil {
		r.m[id] = old
		return err
	}
	return nil
}

// Reassign implementa Registry.
func (r *FileRegistry) Reassign(id, device string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, had := r.m[id]
	if !had {
		return ErrNotFound
	}
	next := old.clone()
	next.Device = device
	r.m[id] = next
	if err := r.flush(); err != nil {
		r.m[id] = old
		return err
	}
	return nil
}

// Get devolve uma cópia da ação.
func (r *FileRegistry) Get(id string) (Action, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.m[id]
	return a.clone(), ok
}

// All devolve cópias ordenadas por ID.
func (r *FileRegistry) All() []Action {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Action, 0, len(r.m))
	for _, a := range r.m {
		out = append(out, a.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (r *FileRegistry) flush() error {
	list := make([]Action, 0, len(r.m))
	for _, a := range r.m {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	data, err := json.MarshalIndent(registryFile{Actions: list}, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(r.path, data)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".registry-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := writeAndClose(tmp, data); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func writeAndClose(f *os.File, data []byte) error {
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
