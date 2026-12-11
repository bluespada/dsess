package dsess

import (
	"encoding/json"
	"sync"
	"testing"
)

func TestKVSetGetDelete_FR017_FR018_FR019(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("name", json.RawMessage(`"first"`)); err != nil {
		t.Fatalf("Set first: %v", err)
	}
	value, ok, err := db.Get("name", GetOptions{})
	if err != nil || !ok || string(value) != `"first"` {
		t.Fatalf("Get first = %s, %v, %v", value, ok, err)
	}
	if _, err := db.Set("name", json.RawMessage(`"second"`)); err != nil {
		t.Fatalf("Set second: %v", err)
	}
	value, ok, err = db.Get("name", GetOptions{})
	if err != nil || !ok || string(value) != `"second"` {
		t.Fatalf("Get second = %s, %v, %v", value, ok, err)
	}
	if _, err := db.Delete("name"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	value, ok, err = db.Get("name", GetOptions{})
	if err != nil || ok {
		t.Fatalf("Get after delete = %s, %v, %v", value, ok, err)
	}
	if _, ok, err := db.Get("never-set", GetOptions{}); err != nil || ok {
		t.Fatalf("Get absent = %v, %v", ok, err)
	}
}

func TestKVDeleteAbsentKeyAppendsTombstone_FR019(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	cellCountBefore := len(db.order)
	if _, err := db.Delete("ghost"); err != nil {
		t.Fatalf("Delete absent key: %v", err)
	}
	if len(db.order) != cellCountBefore+1 {
		t.Fatalf("cell count = %d, want %d", len(db.order), cellCountBefore+1)
	}
}

func TestKVSetRejectsInvalidValue_FR017(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("bad", json.RawMessage("{not json")); err == nil {
		t.Fatal("Set with invalid JSON value succeeded, want error")
	}
	if _, err := db.Set("", json.RawMessage(`1`)); err == nil {
		t.Fatal("Set with empty key succeeded, want error")
	}
}

func TestAllPrefixLeafPathOrder_FR002_FR004(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("todo:1", json.RawMessage(`"a"`)); err != nil {
		t.Fatalf("Set todo:1: %v", err)
	}
	if _, err := db.Set("note:1", json.RawMessage(`"x"`)); err != nil {
		t.Fatalf("Set note:1: %v", err)
	}
	if _, err := db.Set("todo:2", json.RawMessage(`"b"`)); err != nil {
		t.Fatalf("Set todo:2: %v", err)
	}
	if _, err := db.Delete("todo:1"); err != nil {
		t.Fatalf("Delete todo:1: %v", err)
	}
	cells, err := db.All(AllOptions{Prefix: "todo:", LeafPathOnly: true})
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(cells) != 3 {
		t.Fatalf("All count = %d, want 3", len(cells))
	}
	for index := 1; index < len(cells); index++ {
		if db.posByID[cells[index].ID] <= db.posByID[cells[index-1].ID] {
			t.Fatalf("All position order broken at %d: %d after %d", index, db.posByID[cells[index].ID], db.posByID[cells[index-1].ID])
		}
	}
	if cells[2].Kind != kvDeleteKind {
		t.Fatalf("last iterated kind = %q, want tombstone included", cells[2].Kind)
	}
}

func TestShouldAllLeafPathOnlyAfterRewind_FR002_FR020(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	baseRef, err := db.Set("k", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set one: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set two: %v", err)
	}
	if err := db.Rewind(baseRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"three"`)); err != nil {
		t.Fatalf("Set three: %v", err)
	}
	cells, err := db.All(AllOptions{Prefix: "k", LeafPathOnly: true})
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(cells) != 2 {
		t.Fatalf("All count = %d, want 2 leaf-path cells", len(cells))
	}
	if string(cells[0].Payload) != `{"key":"k","value":"one"}` {
		t.Fatalf("first returned payload = %s, want one", cells[0].Payload)
	}
	if string(cells[1].Payload) != `{"key":"k","value":"three"}` {
		t.Fatalf("second returned payload = %s, want three", cells[1].Payload)
	}
}

func TestShouldAllConcurrentlyAfterReopenWithoutDataRace_FR002(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	baseRef, err := db.Set("k", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set one: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set two: %v", err)
	}
	if err := db.Rewind(baseRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"three"`)); err != nil {
		t.Fatalf("Set three: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	var waitGroup sync.WaitGroup
	for workerIndex := 0; workerIndex < 8; workerIndex++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for iteration := 0; iteration < 25; iteration++ {
				cells, allErr := reopenedDB.All(AllOptions{Prefix: "k", LeafPathOnly: true})
				if allErr != nil {
					t.Errorf("All: %v", allErr)
					return
				}
				if len(cells) != 2 {
					t.Errorf("All count = %d, want 2", len(cells))
					return
				}
			}
		}()
	}
	waitGroup.Wait()
}
