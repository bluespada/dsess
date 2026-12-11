package dsess

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShouldSealRetryAfterRotationFailure_FR006_FR028(t *testing.T) {
	skipReadonlyDirectorySealTestOnWindows(t)
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	activeDir := filepath.Join(storeDir, "active")
	t.Cleanup(func() { os.Chmod(activeDir, 0o700) })
	if _, err := db.Set("a", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set a: %v", err)
	}
	if err := os.Chmod(activeDir, 0o500); err != nil {
		t.Fatalf("chmod active dir: %v", err)
	}
	if err := db.SealActiveSegment(); err == nil {
		t.Fatal("seal with unwritable active dir succeeded, want error")
	}
	if _, err := db.Set("b", json.RawMessage(`"two"`)); err == nil {
		t.Fatal("Set b during seal failure succeeded, want error")
	}
	if err := os.Chmod(activeDir, 0o700); err != nil {
		t.Fatalf("restore active dir: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("seal retry: %v", err)
	}
	if _, err := db.Set("b", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set b after seal recovery: %v", err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(storeDir, "MANIFEST-000001.jsonl"))
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	segmentName := firstSegmentFileForTest(t, storeDir)
	if strings.Count(string(manifestBytes), segmentName) != 1 {
		t.Fatalf("MANIFEST mentions segment %s %d times, want 1", segmentName, strings.Count(string(manifestBytes), segmentName))
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	aValue, aOK, aErr := reopenedDB.Get("a", GetOptions{})
	if aErr != nil || !aOK || string(aValue) != `"one"` {
		t.Fatalf("Get a after reopen = %s, %v, %v", aValue, aOK, aErr)
	}
	bValue, bOK, bErr := reopenedDB.Get("b", GetOptions{})
	if bErr != nil || !bOK || string(bValue) != `"two"` {
		t.Fatalf("Get b after reopen = %s, %v, %v", bValue, bOK, bErr)
	}
}

func TestShouldNotMoveLeafWhenPositionCommitFails_FR020(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	firstRef, err := db.Set("k", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set first: %v", err)
	}
	tipRef, err := db.Set("k", json.RawMessage(`"two"`))
	if err != nil {
		t.Fatalf("Set second: %v", err)
	}
	readOnlyFile, err := os.Open(findSingleActiveSegmentPathForTest(t, storeDir))
	if err != nil {
		t.Fatalf("open active segment read-only: %v", err)
	}
	goodActiveFile := db.activeFile
	db.activeFile = readOnlyFile
	err = db.Rewind(firstRef)
	readOnlyFile.Close()
	db.activeFile = goodActiveFile
	if err == nil {
		t.Fatal("Rewind with read-only active file succeeded, want error")
	}
	if db.leaf != string(tipRef) {
		t.Fatalf("leaf after failed rewind = %q, want tip %q", db.leaf, tipRef)
	}
	value, ok, getErr := db.Get("k", GetOptions{})
	if getErr != nil || !ok || string(value) != `"two"` {
		t.Fatalf("Get after failed rewind = %s, %v, %v", value, ok, getErr)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestShouldIgnoreVerifierMutationOfCandidate_FR010(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "mutating", Version: 1, Prototype: struct {
			X int `json:"x"`
		}{}, Verify: func(cell *Cell) error {
			cell.Payload[0] = 'X'
			return nil
		}},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	ref, err := db.Append("mutating", json.RawMessage(`{"x":1}`))
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	storedCell := db.byID[string(ref)]
	if string(storedCell.Payload) != `{"x":1}` {
		t.Fatalf("stored payload = %s, want untouched literal", storedCell.Payload)
	}
}
