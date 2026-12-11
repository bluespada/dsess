package dsess

import (
	"encoding/json"
	"testing"
)

func TestShouldReturnNewestValueWhenKeyOverwritten_FR018(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("k", json.RawMessage(`"old"`)); err != nil {
		t.Fatalf("Set old: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"new"`)); err != nil {
		t.Fatalf("Set new: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{})
	if err != nil || !ok {
		t.Fatalf("Get = %s, %v, %v", value, ok, err)
	}
	if string(value) != `"new"` {
		t.Fatalf("value = %s, want newest literal", value)
	}
}

func TestShouldRestoreValueWhenRewindingPastDelete_FR020(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	setRef, err := db.Set("k", json.RawMessage(`"alive"`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := db.Delete("k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := db.Rewind(setRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{})
	if err != nil || !ok {
		t.Fatalf("Get after rewind past delete = %s, %v, %v", value, ok, err)
	}
	if string(value) != `"alive"` {
		t.Fatalf("value = %s, want alive literal", value)
	}
}

func TestShouldIsolateReturnedPayloadMutation_FR010(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("k", json.RawMessage(`"alpha"`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	returnedValue, ok, err := db.Get("k", GetOptions{})
	if err != nil || !ok {
		t.Fatalf("first Get = %s, %v, %v", returnedValue, ok, err)
	}
	returnedValue[1] = 'X'
	secondValue, ok, err := db.Get("k", GetOptions{})
	if err != nil || !ok {
		t.Fatalf("second Get = %s, %v, %v", secondValue, ok, err)
	}
	if string(secondValue) != `"alpha"` {
		t.Fatalf("value after caller mutation = %s, want alpha literal", secondValue)
	}
}

func TestShouldSkipMalformedKVCellWhenAllMatchesPrefix_FR004(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	malformedCell := buildStagedCellForTest(t, db.byID[db.leaf], `[1,2]`)
	indexCellAndAdvanceLeaf(db, malformedCell, 1)
	if _, err := db.Set("good", json.RawMessage(`"v"`)); err != nil {
		t.Fatalf("Set good: %v", err)
	}
	cells, err := db.All(AllOptions{Prefix: "good", LeafPathOnly: true})
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(cells) != 1 {
		t.Fatalf("All count = %d, want 1 skipping malformed cell", len(cells))
	}
	key, err := readKVCellKey(db, cells[0])
	if err != nil || key != "good" {
		t.Fatalf("iterated key = %q, %v, want good", key, err)
	}
}

func TestShouldRejectEmptyKeyWhenDeleting_FR019(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Delete(""); err == nil {
		t.Fatal("Delete empty key succeeded, want error")
	}
}
