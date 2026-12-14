package app

import (
	"os"

	"golang.org/x/sys/unix"
)

// lockFileExclusive tenta o flock exclusivo sem bloquear; false = já preso por outra instância.
func lockFileExclusive(f *os.File) (bool, error) {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == unix.EWOULDBLOCK {
		return false, nil
	}
	return err == nil, err
}
