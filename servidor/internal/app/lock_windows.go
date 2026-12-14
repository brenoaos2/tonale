package app

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockFileExclusive tenta o LockFileEx exclusivo sem bloquear; false = já preso por outra instância.
func lockFileExclusive(f *os.File) (bool, error) {
	ol := new(windows.Overlapped)
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol)
	if err == windows.ERROR_LOCK_VIOLATION {
		return false, nil
	}
	return err == nil, err
}
