package dsess

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func acquireWriterLock(dir string) (*os.File, error) {
	lockPath := filepath.Join(dir, "LOCK")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open writer lock file: %w", err)
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lockFile.Close()
		return nil, fmt.Errorf("acquire writer lock: %w", err)
	}
	return lockFile, nil
}
