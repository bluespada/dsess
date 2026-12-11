package dsess

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func createStoreWithContractsForTest(t *testing.T, storeDir string, contracts []Contract) {
	t.Helper()
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: contracts})
	if err := db.Close(); err != nil {
		t.Fatalf("Close seeded store: %v", err)
	}
}

func snapshotStoreFilesForTest(t *testing.T, storeDir string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	walkErr := filepath.WalkDir(storeDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		contentBytes, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relativePath, err := filepath.Rel(storeDir, path)
		if err != nil {
			return err
		}
		snapshot[relativePath] = string(contentBytes)
		return nil
	})
	if walkErr != nil {
		t.Fatalf("snapshot store files: %v", walkErr)
	}
	return snapshot
}

func TestShouldReopenStoreWhenContractsMatch_FR003(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	}})
	defer reopenedDB.Close()
	genesisCell := reopenedDB.byID[reopenedDB.leaf]
	if genesisCell == nil || reopenedDB.posByID[genesisCell.ID] != 0 || genesisCell.Kind != genesisKind {
		t.Fatalf("leaf after matching reopen = %+v, want genesis cell at position 0", genesisCell)
	}
}

func TestShouldMatchGenesisMismatchWhenContractVersionChanges_FR003(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "versioned.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	reopenedDB, err := Open(storeDir, &Options{Contracts: []Contract{
		{Name: "versioned.genesis", Version: 2, Prototype: simpleContractPayload{}},
	}})
	if reopenedDB != nil {
		t.Fatalf("reopened DB = %+v, want nil", reopenedDB)
	}
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("reopen version change error = %v, want ErrKindGenesisMismatch", err)
	}
	if !strings.Contains(err.Error(), `kind "versioned.genesis" version mismatch: stored version 1, supplied version 2`) {
		t.Fatalf("reopen version change error = %q, want version mismatch detail", err.Error())
	}
}

func TestShouldMatchGenesisMismatchWhenContractFieldKindChanges_FR003(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "typed.genesis", Version: 1, Prototype: countValueContractPayload{}},
	})
	reopenedDB, err := Open(storeDir, &Options{Contracts: []Contract{
		{Name: "typed.genesis", Version: 1, Prototype: textValueContractPayload{}},
	}})
	if reopenedDB != nil {
		t.Fatalf("reopened DB = %+v, want nil", reopenedDB)
	}
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("reopen field kind change error = %v, want ErrKindGenesisMismatch", err)
	}
	if !strings.Contains(err.Error(), `kind "typed.genesis" hash mismatch: stored hash `) {
		t.Fatalf("reopen field kind change error = %q, want hash mismatch detail", err.Error())
	}
}

func TestShouldMatchGenesisMismatchWhenSuppliedKindMissingFromStore_FR003(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
		{Name: "beta.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	reopenedDB, err := Open(storeDir, &Options{Contracts: []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if reopenedDB != nil {
		t.Fatalf("reopened DB = %+v, want nil", reopenedDB)
	}
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("reopen missing kind error = %v, want ErrKindGenesisMismatch", err)
	}
	if !strings.Contains(err.Error(), `kind "beta.genesis" is extra in store`) {
		t.Fatalf("reopen missing kind error = %q, want beta.genesis extra in store detail", err.Error())
	}
}

func TestShouldMatchGenesisMismatchWhenSuppliedKindExtra_FR003(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	reopenedDB, err := Open(storeDir, &Options{Contracts: []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
		{Name: "gamma.genesis", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if reopenedDB != nil {
		t.Fatalf("reopened DB = %+v, want nil", reopenedDB)
	}
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("reopen extra kind error = %v, want ErrKindGenesisMismatch", err)
	}
	if !strings.Contains(err.Error(), `kind "gamma.genesis" is missing in store`) {
		t.Fatalf("reopen extra kind error = %q, want gamma.genesis missing in store detail", err.Error())
	}
}

func TestShouldRejectEmptyDirWhenValidatingGenesis_FR004(t *testing.T) {
	err := ValidateGenesisContracts("", []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "dir must not be empty") {
		t.Fatalf("ValidateGenesisContracts empty dir error = %v, want dir must not be empty", err)
	}
}

func TestShouldCreateNoFilesWhenValidatingFreshPath_FR004(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), "fresh-store")
	err := ValidateGenesisContracts(storeDir, []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err != nil {
		t.Fatalf("ValidateGenesisContracts fresh path error = %v, want nil", err)
	}
	if _, statErr := os.Stat(storeDir); !os.IsNotExist(statErr) {
		t.Fatalf("fresh store dir stat error = %v, want not exist", statErr)
	}
}

func TestShouldMatchGenesisMismatchWhenPreflightContractsDiffer_FR004(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "versioned.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	err := ValidateGenesisContracts(storeDir, []Contract{
		{Name: "versioned.genesis", Version: 2, Prototype: simpleContractPayload{}},
	})
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("preflight version change error = %v, want ErrKindGenesisMismatch", err)
	}
	if !strings.Contains(err.Error(), `kind "versioned.genesis" version mismatch: stored version 1, supplied version 2`) {
		t.Fatalf("preflight version change error = %q, want version mismatch detail", err.Error())
	}
}

func TestShouldPassValidationWhenPreflightContractsMatch_FR004(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	err := ValidateGenesisContracts(storeDir, []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err != nil {
		t.Fatalf("ValidateGenesisContracts matching contracts error = %v, want nil", err)
	}
}

func TestShouldLeaveStoreFilesUnchangedWhenOpenRejectsContracts_FR003(t *testing.T) {
	storeDir := t.TempDir()
	createStoreWithContractsForTest(t, storeDir, []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	snapshotBefore := snapshotStoreFilesForTest(t, storeDir)
	reopenedDB, err := Open(storeDir, &Options{Contracts: []Contract{
		{Name: "alpha.genesis", Version: 2, Prototype: simpleContractPayload{}},
	}})
	if reopenedDB != nil {
		t.Fatalf("reopened DB = %+v, want nil", reopenedDB)
	}
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("rejected reopen error = %v, want ErrKindGenesisMismatch", err)
	}
	snapshotAfter := snapshotStoreFilesForTest(t, storeDir)
	if !reflect.DeepEqual(snapshotBefore, snapshotAfter) {
		t.Fatalf("store files changed after rejected open: before %#v, after %#v", snapshotBefore, snapshotAfter)
	}
}

func TestShouldMatchGenesisMismatchWhenGenesisFormatIsLegacy_FR008(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	legacyPayload, err := json.Marshal(genesisPayload{Format: 1, SealCells: defaultSealCells, SealBytes: defaultSealBytes})
	if err != nil {
		t.Fatalf("marshal legacy genesis payload: %v", err)
	}
	legacyCell := &Cell{
		ID:        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		ParentID:  "",
		Seq:       "0",
		Timestamp: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		Kind:      genesisKind,
		Payload:   legacyPayload,
	}
	legacyCell.ContentHash = ComputeCellHash(legacyCell)
	activeContent := joinLinesForTest(t, legacyCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "LOCK"), nil, 0o600); err != nil {
		t.Fatalf("write LOCK: %v", err)
	}
	snapshotBefore := snapshotStoreFilesForTest(t, storeDir)
	reopenedDB, err := Open(storeDir, nil)
	if reopenedDB != nil {
		t.Fatalf("reopened DB = %+v, want nil", reopenedDB)
	}
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("legacy genesis open error = %v, want ErrKindGenesisMismatch", err)
	}
	if !strings.Contains(err.Error(), "must be recreated in a new store") {
		t.Fatalf("legacy genesis open error = %q, want recreation direction", err.Error())
	}
	snapshotAfter := snapshotStoreFilesForTest(t, storeDir)
	if !reflect.DeepEqual(snapshotBefore, snapshotAfter) {
		t.Fatalf("store files changed after legacy rejection: before %#v, after %#v", snapshotBefore, snapshotAfter)
	}
}

func TestShouldRejectUncommittedGenesisWhenCommitMarkerMissing_FR003(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell := buildGenesisForLoadTest(t)
	genesisLine, err := marshalCellLineBytes(genesisCell)
	if err != nil {
		t.Fatalf("marshal genesis line: %v", err)
	}
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), genesisLine, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	reopenedDB, err := Open(storeDir, nil)
	if reopenedDB != nil {
		t.Fatalf("reopened DB = %+v, want nil", reopenedDB)
	}
	if err == nil {
		t.Fatal("open with uncommitted genesis succeeded, want error")
	}
	if errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("uncommitted genesis error = %v, want error not matching ErrKindGenesisMismatch", err)
	}
	if !strings.Contains(err.Error(), "not committed") {
		t.Fatalf("uncommitted genesis error = %q, want not committed detail", err.Error())
	}
}

func TestShouldMatchGenesisMismatchWhenSealedGenesisContractsDiffer_FR003(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "alpha.genesis", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if _, err := db.Set("k", json.RawMessage(`1`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB, err := Open(storeDir, &Options{Contracts: []Contract{
		{Name: "alpha.genesis", Version: 2, Prototype: simpleContractPayload{}},
	}})
	if reopenedDB != nil {
		t.Fatalf("reopened DB = %+v, want nil", reopenedDB)
	}
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("sealed genesis reopen error = %v, want ErrKindGenesisMismatch", err)
	}
	if !strings.Contains(err.Error(), `kind "alpha.genesis" version mismatch: stored version 1, supplied version 2`) {
		t.Fatalf("sealed genesis reopen error = %q, want version mismatch detail", err.Error())
	}
}

func TestShouldFailValidationWhenCurrentMissingButSealedSegmentsExist_FR004(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("k", json.RawMessage(`1`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := os.Remove(filepath.Join(storeDir, "CURRENT.json")); err != nil {
		t.Fatalf("remove CURRENT: %v", err)
	}
	err := ValidateGenesisContracts(storeDir, nil)
	wantError := "CURRENT is missing but sealed segments exist in " + storeDir
	if err == nil || !errors.Is(err, ErrCorruptStore) || !strings.Contains(err.Error(), wantError) {
		t.Fatalf("ValidateGenesisContracts error = %v, want ErrCorruptStore with %q", err, wantError)
	}
}

func TestShouldRejectValidationWhenOrphanSegmentFilesExistWithoutCurrentOrManifest_FR004(t *testing.T) {
	storeDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storeDir, "segments"), 0o755); err != nil {
		t.Fatalf("mkdir segments: %v", err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "segments", "orphan.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatalf("write orphan segment: %v", err)
	}
	err := ValidateGenesisContracts(storeDir, nil)
	if !errors.Is(err, ErrCorruptStore) {
		t.Fatalf("ValidateGenesisContracts orphan segments error = %v, want ErrCorruptStore", err)
	}
}
