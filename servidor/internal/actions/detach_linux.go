package actions

import (
	"os/exec"
	"syscall"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// startElevated só existe no Windows.
func startElevated(_ []string, err error) error { return err }
