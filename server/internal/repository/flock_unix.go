//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package repository

import (
	"errors"
	"os"
	"syscall"
)

// tryLock takes f for this process alone. It returns false if somebody else has it.
func tryLock(f *os.File) (bool, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
