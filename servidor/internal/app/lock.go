package app

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrAlreadyRunning indica que outra instância do painel-pc já segura o lock.
var ErrAlreadyRunning = errors.New("o painel-pc já está em execução neste usuário (use `painel-pc open` para abrir a página)")

// acquireLock cria dir e prende o lock de arquivo; o SO o solta se o processo morrer.
func acquireLock(dir string) (release func(), err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	ok, err := lockFileExclusive(f)
	if err != nil || !ok {
		_ = f.Close()
		if err == nil {
			err = ErrAlreadyRunning
		}
		return nil, err
	}
	return func() { _ = f.Close() }, nil // fechar solta o lock
}
