//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package repository

import (
	"errors"
	"os"
)

// Without a lock that ends with the process, two committers could mix up notes.
func tryLock(*os.File) (bool, error) {
	return false, errors.New("the committer does not run on this system")
}
