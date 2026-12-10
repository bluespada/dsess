package dsess

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestShouldSealExactlyAtCellLimitBoundary_FR003(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{SealCells: 3})
	defer db.Close()
	if _, err := db.Set("a", json.RawMessage(`1`)); err != nil {
		t.Fatalf("Set a: %v", err)
	}
	if countSegmentFilesForTest(t, storeDir) != 0 {
		t.Fatal("segment files after genesis plus one cell exist, want 0")
	}
	if _, err := db.Set("b", json.RawMessage(`2`)); err != nil {
		t.Fatalf("Set b: %v", err)
	}
	if countSegmentFilesForTest(t, storeDir) != 1 {
		t.Fatal("segment files at exactly 3 active cells = 1 wanted")
	}
}

func TestShouldSealAtByteLimit_FR004(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{SealBytes: 1})
	defer db.Close()
	if _, err := db.Set("a", json.RawMessage(`1`)); err != nil {
		t.Fatalf("Set a: %v", err)
	}
	if countSegmentFilesForTest(t, storeDir) != 1 {
		t.Fatal("segment files after byte limit append = 1 wanted")
	}
}

func TestShouldRejectSecondConsumeWithinSameBatch_FR014(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{{Name: "result", Version: 1, Prototype: struct {
		Key   string `json:"key"`
		Value int    `json:"value"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	targetRef, err := db.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	leafBeforeBatch := db.leaf
	_, err = db.AppendBatch([]CellInput{
		{Kind: "result", Payload: json.RawMessage(`{"key":"x","value":1}`), Consumes: []Ref{targetRef}},
		{Kind: "result", Payload: json.RawMessage(`{"key":"y","value":2}`), Consumes: []Ref{targetRef}},
	})
	if err == nil {
		t.Fatal("batch with staged double consume succeeded, want error")
	}
	if db.leaf != leafBeforeBatch {
		t.Fatalf("leaf after rejected batch = %q, want %q", db.leaf, leafBeforeBatch)
	}
}

func TestShouldRejectConsumesRefThatDoesNotExist_FR014(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{{Name: "result", Version: 1, Prototype: struct {
		Key   string `json:"key"`
		Value int    `json:"value"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	_, err = db.AppendBatch([]CellInput{{Kind: "result", Payload: json.RawMessage(`{"key":"x","value":1}`), Consumes: []Ref{"missing00000000000000000000000000"}}})
	if err == nil {
		t.Fatal("append consuming nonexistent ref succeeded, want error")
	}
}

func TestShouldRejectEmptyBatch_FR015(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.AppendBatch(nil); err == nil {
		t.Fatal("empty batch succeeded, want error")
	}
}

func TestShouldIgnoreVerifierMutationOfCandidateCell_FR010(t *testing.T) {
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
		t.Fatalf("Append mutating kind: %v", err)
	}
	storedCell := db.byID[string(ref)]
	if storedCell == nil {
		t.Fatalf("stored cell %s missing", ref)
	}
	if string(storedCell.Payload) != `{"x":1}` {
		t.Fatalf("stored payload = %s, want original literal", storedCell.Payload)
	}
}

func TestShouldBlockAppendsAfterSealFailure_FR006(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	db.sealErr = errors.New("seal failed")
	if _, err := db.Set("k", json.RawMessage(`1`)); err == nil {
		t.Fatal("Set during seal failure succeeded, want error")
	}
	if err := db.Rewind(Ref(db.leaf)); err == nil {
		t.Fatal("Rewind during seal failure succeeded, want error")
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment clearing failure: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`1`)); err != nil {
		t.Fatalf("Set after seal recovery: %v", err)
	}
}
