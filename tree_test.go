package dsess

import (
	"encoding/json"
	"testing"
)

func TestRewindRetainsHistoryAndBranches_FR020_FR021(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	firstRef, err := db.Set("k", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set first: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set second: %v", err)
	}
	abandonedLeaf := db.leaf
	if err := db.Rewind(firstRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if db.leaf != string(firstRef) {
		t.Fatalf("leaf after rewind = %q, want %q", db.leaf, firstRef)
	}
	if _, err := db.Set("k", json.RawMessage(`"branch"`)); err != nil {
		t.Fatalf("Set branch: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{})
	if err != nil || !ok || string(value) != `"branch"` {
		t.Fatalf("Get on branch = %s, %v, %v", value, ok, err)
	}
	if _, exists := db.byID[abandonedLeaf]; !exists {
		t.Fatal("abandoned branch cell was deleted by rewind")
	}
	for _, cell := range collectLeafPathCells(db) {
		if cell.ID == abandonedLeaf {
			t.Fatal("abandoned tip is on the new leaf path")
		}
	}
}

func TestRewindSurvivesReopen_FR020(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	firstRef, err := db.Set("k", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set first: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set second: %v", err)
	}
	if err := db.Rewind(firstRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if reopenedDB.leaf != string(firstRef) {
		t.Fatalf("leaf after reopen = %q, want rewound %q", reopenedDB.leaf, firstRef)
	}
	value, ok, err := reopenedDB.Get("k", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get after reopen = %s, %v, %v", value, ok, err)
	}
}

func TestRewindNonexistentRefFails_FR020(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if err := db.Rewind(Ref("missing00000000000000000000000000")); err == nil {
		t.Fatal("Rewind to nonexistent ref succeeded, want error")
	}
}
