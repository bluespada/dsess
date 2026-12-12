package dsess

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type inspectAlphaV2Payload struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
}

func TestShouldInspectHashStoreWhileWriterHoldsItOpen_FR001_FR002_FR003(t *testing.T) {
	storeDir := t.TempDir()
	opts := &Options{SealCells: 7, SealBytes: 99, MaxPayloadBytes: 12345, Contracts: []Contract{{Name: "alpha.kind", Version: 1, Prototype: simpleContractPayload{}}}}
	db := openDurableDBForTest(t, storeDir, opts)
	genesisSeq := db.byID[db.leaf].Seq
	alphaRef, err := db.Append("alpha.kind", json.RawMessage(`{"text":"a"}`))
	if err != nil {
		t.Fatalf("Append alpha.kind: %v", err)
	}
	alphaSeq := db.byID[string(alphaRef)].Seq
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.ForkLeaf(nil); err != nil {
		t.Fatalf("ForkLeaf: %v", err)
	}
	forkSeq := db.byID[db.order[len(db.order)-1]].Seq
	beforeSnapshot := snapshotStoreFilesForTest(t, storeDir)
	metadata, err := InspectStore(storeDir)
	if err != nil {
		t.Fatalf("InspectStore while writer open: %v", err)
	}
	afterSnapshot := snapshotStoreFilesForTest(t, storeDir)
	if len(afterSnapshot) != len(beforeSnapshot) {
		t.Fatalf("store file count after inspection while open = %d, want %d", len(afterSnapshot), len(beforeSnapshot))
	}
	for path, content := range beforeSnapshot {
		if afterSnapshot[path] != content {
			t.Fatalf("store file %s changed after inspection while open", path)
		}
	}
	if metadata.Format != 4 || metadata.SealCells != 7 || metadata.SealBytes != 99 || metadata.MaxPayloadBytes != 12345 || metadata.DisableHash {
		t.Fatalf("inspected genesis facts = format %d sealCells %d sealBytes %d maxPayloadBytes %d disableHash %t, want 4/7/99/12345/false", metadata.Format, metadata.SealCells, metadata.SealBytes, metadata.MaxPayloadBytes, metadata.DisableHash)
	}
	contractNames := make([]string, 0, len(metadata.Contracts))
	foundAlpha := false
	for _, contract := range metadata.Contracts {
		contractNames = append(contractNames, contract.Name)
		if contract.Name == "alpha.kind" {
			foundAlpha = true
			if contract.Version != 1 || len(contract.Hash) != 64 {
				t.Fatalf("alpha contract metadata = %+v, want version 1 with 64-char hash", contract)
			}
		}
	}
	if strings.Join(contractNames, ",") != "alpha.kind,consume,fork,genesis,kv.delete,kv.set,position" {
		t.Fatalf("inspected contract order = %v, want canonical sorted names", contractNames)
	}
	if !foundAlpha {
		t.Fatalf("inspected contracts = %+v, want alpha.kind present", metadata.Contracts)
	}
	if len(metadata.Edits) != 4 {
		t.Fatalf("inspected edit count = %d, want snapshot, seal, fork, seal: %+v", len(metadata.Edits), metadata.Edits)
	}
	if metadata.Edits[0].Type != "snapshot" {
		t.Fatalf("first inspected edit = %+v, want snapshot", metadata.Edits[0])
	}
	sealEdit := metadata.Edits[1]
	if sealEdit.Type != "seal" || sealEdit.Segment == "" || sealEdit.SeqLo != genesisSeq || sealEdit.SeqHi != alphaSeq || sealEdit.Cells != 2 || sealEdit.Bytes <= 0 || len(sealEdit.MerkleRoot) != 64 {
		t.Fatalf("seal edit = %+v, want seal of genesis and alpha with populated facts", sealEdit)
	}
	forkEdit := metadata.Edits[2]
	if forkEdit.Type != "fork" || forkEdit.LevelID == "" || forkEdit.Segment != forkEdit.LevelID+".jsonl" || forkEdit.FromRef != string(alphaRef) || forkEdit.FromSeq != alphaSeq {
		t.Fatalf("fork edit = %+v, want fork from alpha ref and seq into its level segment", forkEdit)
	}
	forkSealEdit := metadata.Edits[3]
	if forkSealEdit.Type != "seal" || forkSealEdit.Segment != forkEdit.Segment || forkSealEdit.SeqLo != forkSeq || forkSealEdit.SeqHi != forkSeq || forkSealEdit.Cells != 1 || forkSealEdit.Bytes <= 0 || len(forkSealEdit.MerkleRoot) != 64 {
		t.Fatalf("fork seal edit = %+v, want auto-seal of the single fork cell in its level segment", forkSealEdit)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	closedMetadata, err := InspectStore(storeDir)
	if err != nil {
		t.Fatalf("InspectStore after close: %v", err)
	}
	if closedMetadata.Format != 4 || len(closedMetadata.Contracts) != len(metadata.Contracts) || len(closedMetadata.Edits) != len(metadata.Edits) {
		t.Fatalf("closed inspection = %+v, want same facts as while open", closedMetadata)
	}
}

func TestShouldInspectNumericStoreWithoutModifyingFiles_FR001_FR003(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	beforeSnapshot := snapshotStoreFilesForTest(t, storeDir)
	metadata, err := InspectStore(storeDir)
	if err != nil {
		t.Fatalf("InspectStore numeric: %v", err)
	}
	if !metadata.DisableHash {
		t.Fatal("inspected numeric store disableHash = false, want true")
	}
	afterSnapshot := snapshotStoreFilesForTest(t, storeDir)
	if len(afterSnapshot) != len(beforeSnapshot) {
		t.Fatalf("store file count after inspection = %d, want %d", len(afterSnapshot), len(beforeSnapshot))
	}
	for path, content := range beforeSnapshot {
		if afterSnapshot[path] != content {
			t.Fatalf("store file %s changed after inspection", path)
		}
	}
}

func TestShouldRejectInspectStoreOnEmptyDir_FR004(t *testing.T) {
	if _, err := InspectStore(""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("InspectStore empty dir error = %v, want ErrInvalidInput", err)
	}
}

func TestShouldRejectInspectStoreOnMissingDirAndCreateNothing_FR004(t *testing.T) {
	storeDir := t.TempDir()
	missingDir := filepath.Join(storeDir, "missing-store")
	if _, err := InspectStore(missingDir); !errors.Is(err, ErrStoreIO) {
		t.Fatalf("InspectStore missing dir error = %v, want ErrStoreIO", err)
	}
	if _, err := os.Stat(missingDir); !os.IsNotExist(err) {
		t.Fatalf("missing dir stat error = %v, want not-exist after inspection", err)
	}
}

func TestShouldRejectInspectStoreOnGenuineFormat3Store_FR004(t *testing.T) {
	storeDir := buildLegacyFormat3StoreForTest(t, false)
	if _, err := InspectStore(storeDir); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("InspectStore format 3 error = %v, want ErrKindGenesisMismatch", err)
	}
}

func TestShouldIgnoresTornFinalManifestLineWhenInspecting_FR005(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	beforeMetadata, err := InspectStore(storeDir)
	if err != nil {
		t.Fatalf("InspectStore before torn tail: %v", err)
	}
	manifestPath := filepath.Join(storeDir, "MANIFEST-000001.jsonl")
	manifestFile, err := os.OpenFile(manifestPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("open manifest for torn tail: %v", err)
	}
	if _, err := manifestFile.WriteString(`{"type":"seal","seg`); err != nil {
		t.Fatalf("write torn manifest tail: %v", err)
	}
	if err := manifestFile.Close(); err != nil {
		t.Fatalf("close manifest after torn tail: %v", err)
	}
	afterMetadata, err := InspectStore(storeDir)
	if err != nil {
		t.Fatalf("InspectStore with torn manifest tail: %v", err)
	}
	if !reflect.DeepEqual(afterMetadata.Edits, beforeMetadata.Edits) {
		t.Fatalf("edits after torn tail = %+v, want committed %+v", afterMetadata.Edits, beforeMetadata.Edits)
	}
}

func TestShouldInspectBatchWithPerIndexErrorHandler_FR001_FR002(t *testing.T) {
	parentDir := t.TempDir()
	hashDir := filepath.Join(parentDir, "hash-store")
	hashDB := openDurableDBForTest(t, hashDir, nil)
	if _, err := hashDB.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha hash store: %v", err)
	}
	if err := hashDB.Close(); err != nil {
		t.Fatalf("Close hash store: %v", err)
	}
	numericDir := filepath.Join(parentDir, "numeric-store")
	numericDB := openDurableDBForTest(t, numericDir, &Options{DisableHash: true})
	if _, err := numericDB.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha numeric store: %v", err)
	}
	if err := numericDB.Close(); err != nil {
		t.Fatalf("Close numeric store: %v", err)
	}
	dirs := []string{hashDir, filepath.Join(parentDir, "missing-store"), numericDir, ""}
	var handlerIndexes []int
	var handlerErrs []error
	results := Inspect(dirs, func(index int, err error) {
		handlerIndexes = append(handlerIndexes, index)
		handlerErrs = append(handlerErrs, err)
	})
	if len(results) != len(dirs) {
		t.Fatalf("Inspect result count = %d, want %d aligned entries", len(results), len(dirs))
	}
	if results[0].Format != 4 || results[0].DisableHash {
		t.Fatalf("batch result 0 = %+v, want format 4 hash mode", results[0])
	}
	if !reflect.DeepEqual(results[1], Metadata{}) {
		t.Fatalf("batch result 1 = %+v, want zero Metadata at failed index", results[1])
	}
	if results[2].Format != 4 || !results[2].DisableHash {
		t.Fatalf("batch result 2 = %+v, want format 4 numeric mode", results[2])
	}
	if !reflect.DeepEqual(results[3], Metadata{}) {
		t.Fatalf("batch result 3 = %+v, want zero Metadata at failed index", results[3])
	}
	if len(handlerIndexes) != 2 || handlerIndexes[0] != 1 || handlerIndexes[1] != 3 {
		t.Fatalf("handler indexes = %v, want [1 3] in input order", handlerIndexes)
	}
	if !errors.Is(handlerErrs[0], ErrStoreIO) {
		t.Fatalf("handler error 0 = %v, want ErrStoreIO", handlerErrs[0])
	}
	if !errors.Is(handlerErrs[1], ErrInvalidInput) {
		t.Fatalf("handler error 1 = %v, want ErrInvalidInput", handlerErrs[1])
	}
}

func TestShouldInspectBatchWithNilHandlerAndEmptySlice_FR002_FR003(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	results := Inspect([]string{storeDir, filepath.Join(storeDir, "missing")}, nil)
	if len(results) != 2 || results[0].Format != 4 || results[1].Format != 0 {
		t.Fatalf("nil-handler batch results = %+v, want format 4 then zero", results)
	}
	handlerCalled := false
	emptyResults := Inspect(nil, func(index int, err error) { handlerCalled = true })
	if len(emptyResults) != 0 {
		t.Fatalf("empty batch result count = %d, want 0", len(emptyResults))
	}
	if handlerCalled {
		t.Fatal("empty batch called the error handler")
	}
}

func TestShouldInspectOpenDurableDB_FR004(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	methodMetadata, err := db.Inspect()
	if err != nil {
		t.Fatalf("DB Inspect while open: %v", err)
	}
	storeMetadata, err := InspectStore(storeDir)
	if err != nil {
		t.Fatalf("InspectStore while open: %v", err)
	}
	if !reflect.DeepEqual(methodMetadata, storeMetadata) {
		t.Fatalf("DB Inspect = %+v, want same facts as InspectStore %+v", methodMetadata, storeMetadata)
	}
}

func TestShouldInspectMemoryDBWithoutEdits_FR004(t *testing.T) {
	db, err := OpenMemory(&Options{DisableHash: true, Contracts: []Contract{{Name: "alpha.kind", Version: 1, Prototype: simpleContractPayload{}}}})
	if err != nil {
		t.Fatalf("OpenMemory numeric: %v", err)
	}
	defer db.Close()
	metadata, err := db.Inspect()
	if err != nil {
		t.Fatalf("DB Inspect memory: %v", err)
	}
	if metadata.Format != 4 || !metadata.DisableHash || metadata.MaxPayloadBytes != 16777216 {
		t.Fatalf("memory metadata = %+v, want format 4 numeric with default payload limit", metadata)
	}
	if len(metadata.Edits) != 0 {
		t.Fatalf("memory metadata edits = %+v, want none", metadata.Edits)
	}
	foundAlpha := false
	for _, contract := range metadata.Contracts {
		if contract.Name == "alpha.kind" && contract.Version == 1 {
			foundAlpha = true
		}
	}
	if !foundAlpha {
		t.Fatalf("memory metadata contracts = %+v, want alpha.kind v1 present", metadata.Contracts)
	}
}

func TestShouldInspectBatchWhileWriterHoldsStoreOpen_FR005(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	var handlerIndexes []int
	results := Inspect([]string{storeDir, filepath.Join(storeDir, "missing")}, func(index int, err error) {
		handlerIndexes = append(handlerIndexes, index)
	})
	if len(results) != 2 || results[0].Format != 4 || results[1].Format != 0 {
		t.Fatalf("batch while writer open results = %+v, want format 4 then zero", results)
	}
	if len(handlerIndexes) != 1 || handlerIndexes[0] != 1 {
		t.Fatalf("handler indexes = %v, want [1]", handlerIndexes)
	}
}

func TestShouldRejectDBInspectWhenClosedOrNil_FR004(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := db.Inspect(); !errors.Is(err, ErrDBClosed) {
		t.Fatalf("closed DB Inspect error = %v, want ErrDBClosed", err)
	}
	var nilDB *DB
	if _, err := nilDB.Inspect(); !errors.Is(err, ErrDBClosed) {
		t.Fatalf("nil DB Inspect error = %v, want ErrDBClosed", err)
	}
}

func TestShouldRejectInspectStoreOnExistingEmptyDir_FR004(t *testing.T) {
	storeDir := t.TempDir()
	if _, err := InspectStore(storeDir); !errors.Is(err, ErrStoreIO) {
		t.Fatalf("InspectStore existing empty dir error = %v, want ErrStoreIO", err)
	}
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		t.Fatalf("read empty dir after inspection: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("empty dir entries after inspection = %v, want none created", entries)
	}
}

func TestShouldRejectInspectStoreWithCorruptCurrentFile_FR004(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "CURRENT.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write corrupt CURRENT: %v", err)
	}
	if _, err := InspectStore(storeDir); !errors.Is(err, ErrCorruptStore) {
		t.Fatalf("InspectStore corrupt CURRENT error = %v, want ErrCorruptStore", err)
	}
}

func TestShouldRejectInspectStoreWithCorruptManifestLine_FR004(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	manifestPath := filepath.Join(storeDir, "MANIFEST-000001.jsonl")
	manifestFile, err := os.OpenFile(manifestPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("open manifest: %v", err)
	}
	if _, err := manifestFile.WriteString("{not json\n"); err != nil {
		t.Fatalf("write corrupt manifest line: %v", err)
	}
	if err := manifestFile.Close(); err != nil {
		t.Fatalf("close manifest: %v", err)
	}
	if _, err := InspectStore(storeDir); !errors.Is(err, ErrCorruptStore) {
		t.Fatalf("InspectStore corrupt manifest error = %v, want ErrCorruptStore", err)
	}
}

func TestShouldRejectInspectStoreOnGenuineFormat3SealedStore_FR004(t *testing.T) {
	storeDir := buildLegacyFormat3StoreForTest(t, true)
	if _, err := InspectStore(storeDir); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("InspectStore sealed format 3 error = %v, want ErrKindGenesisMismatch", err)
	}
}

func TestShouldInspectMemoryGenesisContractsAfterReplacementFork_FR004(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{{Name: "alpha.kind", Version: 1, Prototype: simpleContractPayload{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Append("alpha.kind", json.RawMessage(`{"text":"a"}`)); err != nil {
		t.Fatalf("Append alpha v1: %v", err)
	}
	replacementContracts := []Contract{{Name: "alpha.kind", Version: 2, Prototype: inspectAlphaV2Payload{}}}
	if err := db.ForkLeaf(replacementContracts); err != nil {
		t.Fatalf("ForkLeaf replacement: %v", err)
	}
	if _, err := db.Append("alpha.kind", json.RawMessage(`{"text":"b","count":2}`)); err != nil {
		t.Fatalf("Append alpha v2: %v", err)
	}
	metadata, err := db.Inspect()
	if err != nil {
		t.Fatalf("DB Inspect after replacement fork: %v", err)
	}
	for _, contract := range metadata.Contracts {
		if contract.Name == "alpha.kind" && contract.Version != 1 {
			t.Fatalf("memory metadata alpha version = %d, want genesis version 1 after replacement fork", contract.Version)
		}
	}
}

func TestShouldInspectManyDuplicateStoresInParallel_FR001(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	dirs := make([]string, 40)
	for index := range dirs {
		dirs[index] = storeDir
	}
	handlerCalls := 0
	results := Inspect(dirs, func(index int, err error) { handlerCalls++ })
	if len(results) != 40 {
		t.Fatalf("duplicate batch result count = %d, want 40", len(results))
	}
	for index, result := range results {
		if result.Format != 4 {
			t.Fatalf("duplicate batch result %d format = %d, want 4", index, result.Format)
		}
	}
	if handlerCalls != 0 {
		t.Fatalf("duplicate batch handler calls = %d, want 0", handlerCalls)
	}
}

func TestShouldInspectStoreDuringFirstSeal_FR003(t *testing.T) {
	for trial := 0; trial < 25; trial++ {
		storeDir := t.TempDir()
		db := openDurableDBForTest(t, storeDir, nil)
		if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
			t.Fatalf("trial %d Set alpha: %v", trial, err)
		}
		stopInspecting := make(chan struct{})
		inspectErr := make(chan error, 1)
		var inspector sync.WaitGroup
		inspector.Add(1)
		go func() {
			defer inspector.Done()
			for {
				select {
				case <-stopInspecting:
					return
				default:
				}
				if _, err := InspectStore(storeDir); err != nil {
					select {
					case inspectErr <- err:
					default:
					}
					return
				}
			}
		}()
		sealErr := db.SealActiveSegment()
		close(stopInspecting)
		inspector.Wait()
		if sealErr != nil {
			t.Fatalf("trial %d SealActiveSegment: %v", trial, sealErr)
		}
		select {
		case err := <-inspectErr:
			t.Fatalf("trial %d InspectStore during first seal: %v", trial, err)
		default:
		}
		if err := db.Close(); err != nil {
			t.Fatalf("trial %d Close: %v", trial, err)
		}
	}
}
