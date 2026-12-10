package dsess

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSecondWritableOpenRefused_FR029(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("second writable open succeeded, want error")
	}
}

func TestOpenAfterCloseSucceeds_FR030(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
}

func buildActiveSegmentPathForTest(storeDir string, seqLo int64) string {
	return filepath.Join(storeDir, "active", formatSegmentFileName(seqLo))
}

func appendRawBytesForTest(t *testing.T, path string, rawBytes []byte) {
	t.Helper()
	fileHandle, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer fileHandle.Close()
	if _, err := fileHandle.Write(rawBytes); err != nil {
		t.Fatalf("append %s: %v", path, err)
	}
	if err := fileHandle.Sync(); err != nil {
		t.Fatalf("sync %s: %v", path, err)
	}
}
