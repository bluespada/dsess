package dsess

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestShouldReturnErrDBClosedWhenGetRunsOnClosedDB_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, _, err = db.Get("k", GetOptions{})
	if !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Get on closed DB error = %v, want ErrDBClosed", err)
	}
}

func TestShouldReturnErrDBClosedWhenFindRunsOnClosedDB_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err = db.Find(FindQuery{Text: "alpha"})
	if !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Find on closed DB error = %v, want ErrDBClosed", err)
	}
}

func TestShouldReturnErrDBClosedWhenSetUsesEmptyKeyOnClosedDB_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err = db.Set("", json.RawMessage(`1`))
	if !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Set empty key on closed DB error = %v, want ErrDBClosed", err)
	}
	if errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Set empty key on closed DB error = %v, want precedence over ErrInvalidInput", err)
	}
}

func TestShouldReturnErrDBClosedWhenSetUsesInvalidValueOnClosedDB_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err = db.Set("k", json.RawMessage(`{invalid`))
	if !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Set invalid value on closed DB error = %v, want ErrDBClosed", err)
	}
	if errors.Is(err, ErrMarshalFailed) {
		t.Fatalf("Set invalid value on closed DB error = %v, want precedence over ErrMarshalFailed", err)
	}
}

func TestShouldReturnErrDBClosedWhenDeleteUsesEmptyKeyOnClosedDB_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err = db.Delete("")
	if !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Delete empty key on closed DB error = %v, want ErrDBClosed", err)
	}
	if errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Delete empty key on closed DB error = %v, want precedence over ErrInvalidInput", err)
	}
}

func TestShouldReturnErrInvalidInputWhenOpenUsesEmptyDir_FR015(t *testing.T) {
	_, err := Open("", nil)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Open empty dir error = %v, want ErrInvalidInput", err)
	}
}

func TestShouldReturnErrInvalidInputWhenSetUsesEmptyKeyOnOpenDB_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	_, err = db.Set("", json.RawMessage(`1`))
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Set empty key error = %v, want ErrInvalidInput", err)
	}
}

func TestShouldReturnErrInvalidInputWhenAppendUsesInvalidJSONPayload_FR015(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "failure.note", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	_, err = db.Append("failure.note", json.RawMessage(`{invalid`))
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Append invalid JSON payload error = %v, want ErrInvalidInput", err)
	}
}

func TestShouldReturnErrInvalidInputWhenAppendUsesUnresolvedDep_FR015(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "failure.note", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	_, err = db.AppendBatch([]CellInput{
		{Kind: "failure.note", Payload: json.RawMessage(`{"text":"x"}`), Deps: []Ref{"missing-dep"}},
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Append unresolved dep error = %v, want ErrInvalidInput", err)
	}
}

func TestShouldReturnErrInvalidInputWhenRewindUsesMissingTarget_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	err = db.Rewind(Ref("missing-target"))
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Rewind missing target error = %v, want ErrInvalidInput", err)
	}
}

func TestShouldReturnErrAlreadyConsumedWhenConsumeRepeatsRef_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	targetRef, err := db.Set("k", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := db.Consume(targetRef); err != nil {
		t.Fatalf("Consume first: %v", err)
	}
	_, err = db.Consume(targetRef)
	if !errors.Is(err, ErrAlreadyConsumed) {
		t.Fatalf("second Consume error = %v, want ErrAlreadyConsumed", err)
	}
}

func TestShouldReturnErrKindNotRegisteredWhenAppendUsesUnknownKind_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	_, err = db.Append("failure.unknown", json.RawMessage(`{"text":"x"}`))
	if !errors.Is(err, ErrKindNotRegistered) {
		t.Fatalf("Append unknown kind error = %v, want ErrKindNotRegistered", err)
	}
}

func TestShouldReturnErrVerifierRejectedAndCallerErrorWhenVerifierRejects_FR015(t *testing.T) {
	verifierSentinel := errors.New("caller verifier rejection")
	db, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "failure.verified", Version: 1, Prototype: simpleContractPayload{}, Verify: func(cell *Cell) error {
			return verifierSentinel
		}},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	_, err = db.Append("failure.verified", json.RawMessage(`{"text":"x"}`))
	if !errors.Is(err, ErrVerifierRejected) {
		t.Fatalf("Append verifier rejection error = %v, want ErrVerifierRejected", err)
	}
	if !errors.Is(err, verifierSentinel) {
		t.Fatalf("Append verifier rejection error = %v, want caller verifier error", err)
	}
}

func TestShouldReturnErrCorruptStoreWhenSealedSegmentByteChanges_FR017(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("a", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	segmentName := firstSegmentFileForTest(t, storeDir)
	segmentPath := filepath.Join(storeDir, "segments", segmentName)
	segmentBytes, err := os.ReadFile(segmentPath)
	if err != nil {
		t.Fatalf("read sealed segment: %v", err)
	}
	tamperIndex := bytes.Index(segmentBytes, []byte(`"one"`))
	if tamperIndex < 0 {
		t.Fatalf("sealed segment %s does not contain set value", segmentName)
	}
	segmentBytes[tamperIndex+1] = 'p'
	if err := os.WriteFile(segmentPath, segmentBytes, 0o600); err != nil {
		t.Fatalf("write tampered sealed segment: %v", err)
	}
	_, err = Open(storeDir, nil)
	if !errors.Is(err, ErrCorruptStore) {
		t.Fatalf("Open tampered sealed segment error = %v, want ErrCorruptStore", err)
	}
}

func TestShouldReturnErrSealFailedWhenSealingWithReadonlyActiveDir_FR015(t *testing.T) {
	skipReadonlyDirectorySealTestOnWindows(t)
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	activeDir := filepath.Join(storeDir, "active")
	t.Cleanup(func() { os.Chmod(activeDir, 0o700) })
	if _, err := db.Set("a", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := os.Chmod(activeDir, 0o500); err != nil {
		t.Fatalf("chmod active dir: %v", err)
	}
	err := db.SealActiveSegment()
	if err := os.Chmod(activeDir, 0o700); err != nil {
		t.Fatalf("restore active dir: %v", err)
	}
	if !errors.Is(err, ErrSealFailed) {
		t.Fatalf("SealActiveSegment with readonly active dir error = %v, want ErrSealFailed", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestShouldReturnErrStoreIOWhenOpenPathIsRegularFile_FR015(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "regular-file")
	if err := os.WriteFile(storePath, []byte("not a store"), 0o600); err != nil {
		t.Fatalf("write regular file: %v", err)
	}
	_, err := Open(storePath, nil)
	if !errors.Is(err, ErrStoreIO) {
		t.Fatalf("Open regular file path error = %v, want ErrStoreIO", err)
	}
}

func TestShouldReturnErrStoreIOWhenSecondWritableOpenRuns_FR015(t *testing.T) {
	storeDir := t.TempDir()
	firstDB := openDurableDBForTest(t, storeDir, nil)
	defer firstDB.Close()
	secondDB, err := Open(storeDir, nil)
	if secondDB != nil {
		t.Fatalf("second Open DB = %+v, want nil", secondDB)
	}
	if !errors.Is(err, ErrStoreIO) {
		t.Fatalf("second writable Open error = %v, want ErrStoreIO", err)
	}
}

func TestShouldReturnErrInvalidInputWhenSetUsesInvalidValue_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	_, err = db.Set("k", json.RawMessage(`{invalid`))
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Set invalid value error = %v, want ErrInvalidInput", err)
	}
}

func TestShouldReturnErrKindGenesisMismatchWhenContractVersionChanges_FR015(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "failure.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	err := ValidateGenesisContracts(storeDir, []Contract{
		{Name: "failure.genesis", Version: 2, Prototype: simpleContractPayload{}},
	})
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("ValidateGenesisContracts version change error = %v, want ErrKindGenesisMismatch", err)
	}
}
