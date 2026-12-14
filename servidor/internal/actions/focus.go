package actions

import "errors"

// argClose é o `arg` de `run` que pede para fechar o app.
const argClose = "close"

const noFocusMsg = "não dá para trazer para a frente"

// ErrNoFocus: o sistema não deixa trazer a janela para a frente.
var ErrNoFocus = errors.New("não é possível trazer a janela para a frente")

// Window é a janela principal de um app. Front: é a janela em primeiro plano.
type Window struct {
	ID    uint64
	Front bool
}

// WindowManager encontra e movimenta janelas de um grupo de processos.
type WindowManager interface {
	// Find devolve a janela usada por último entre os processos; false se não há.
	Find(pids []int) (Window, bool, error)
	// IsFront diz se a janela em primeiro plano é de um destes processos.
	IsFront(pids []int) bool
	Activate(w Window) error
	Minimize(w Window) error
}

// Closer é o executor que sabe fechar o que abriu.
type Closer interface {
	Close(a Action, force bool) error
}
