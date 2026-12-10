package dsess

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestShouldRejectGetWhenDBClosed_FR018(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, _, err = db.Get("k", GetOptions{})
	if err == nil || !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Get error = %v, want db is closed", err)
	}
}

func TestShouldRejectFindWhenDBClosed_FR022(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err = db.Find(FindQuery{Text: "alpha"})
	if err == nil || !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Find error = %v, want db is closed", err)
	}
}

func TestShouldRejectIterWhenDBClosed_FR025(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err = db.Iter(IterOptions{})
	if err == nil || !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Iter error = %v, want db is closed", err)
	}
}

func TestShouldRejectRewindWhenDBClosed_FR020(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	targetRef, err := db.Set("k", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	err = db.Rewind(targetRef)
	if err == nil || !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Rewind error = %v, want db is closed", err)
	}
}

func TestShouldRejectSealWhenDBClosed_FR006(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	err = db.SealActiveSegment()
	if err == nil || !errors.Is(err, ErrDBClosed) {
		t.Fatalf("SealActiveSegment error = %v, want db is closed", err)
	}
}

func TestShouldRewindToGenesisCell_FR020(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	genesisRef := Ref(db.order[0])
	if _, err := db.Set("k", json.RawMessage(`1`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := db.Rewind(genesisRef); err != nil {
		t.Fatalf("Rewind to genesis: %v", err)
	}
	if db.leaf != string(genesisRef) {
		t.Fatalf("leaf = %q, want genesis %q", db.leaf, genesisRef)
	}
	_, ok, err := db.Get("k", GetOptions{})
	if err != nil || ok {
		t.Fatalf("Get k at genesis = %v, %v, want absent", ok, err)
	}
}

func TestShouldWriteNoCellWhenRewindingToCurrentLeaf_FR020(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("k", json.RawMessage(`1`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	cellCountBefore := len(db.order)
	if err := db.Rewind(Ref(db.leaf)); err != nil {
		t.Fatalf("Rewind to current leaf: %v", err)
	}
	if len(db.order) != cellCountBefore {
		t.Fatalf("cell count = %d, want unchanged %d", len(db.order), cellCountBefore)
	}
}
