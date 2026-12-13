//go:build !windows

package persist

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// TryLockFile attempts an exclusive advisory lock without blocking.
func TryLockFile(file *os.File) (bool, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return false, nil
	}
	return false, err
}

// UnlockFile releases the advisory lock held by file.
func UnlockFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_UN)
}
