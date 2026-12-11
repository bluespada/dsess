package dsess

import (
	"fmt"
	"os"
	"path/filepath"
)

func acquireWriterLock(dir string) (*os.File, error) {
	lockPath := filepath.Join(dir, "LOCK")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("%w: open writer lock file: %w", ErrStoreIO, err)
	}
	if err := lockFileExclusive(lockFile); err != nil {
		lockFile.Close()
		return nil, fmt.Errorf("%w: acquire writer lock: %w", ErrStoreIO, err)
	}
	return lockFile, nil
}
