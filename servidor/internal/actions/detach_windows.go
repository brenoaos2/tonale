package actions

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

// startElevated abre programas que pedem elevação (Gerenciador de Tarefas,
// Editor do Registro): o CreateProcess os recusa. ShellExecute não passa por
// interpretador de comandos, e é o Windows que pede a confirmação quando precisa.
func startElevated(argv []string, cause error) error {
	if !errors.Is(cause, windows.ERROR_ELEVATION_REQUIRED) {
		return cause
	}
	file, err := windows.UTF16PtrFromString(argv[0])
	if err != nil {
		return cause
	}
	args, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(argv[1:]))
	if err != nil {
		return cause
	}
	return windows.ShellExecute(0, nil, file, args, nil, windows.SW_SHOWNORMAL)
}
