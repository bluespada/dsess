//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package dsess

import (
	"fmt"
	"os"
	"syscall"
)

func lockFileExclusive(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

func syncDirectoryPath(dir string) error {
	dirFile, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("%w: open directory %s: %w", ErrStoreIO, dir, err)
	}
	defer dirFile.Close()
	if err := dirFile.Sync(); err != nil {
		return fmt.Errorf("%w: sync directory %s: %w", ErrStoreIO, dir, err)
	}
	return nil
}
