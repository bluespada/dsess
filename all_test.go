package dsess

import (
	"encoding/json"
	"testing"
)

func TestShouldAllReturnEveryRecordAcrossForkBranches_FR001(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	genesisID := db.leaf
	alphaRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	betaRef, err := db.Set("beta", json.RawMessage(`"two"`))
	if err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	if err := db.Fork(alphaRef, nil); err != nil {
		t.Fatalf("Fork at alpha: %v", err)
	}
	gammaRef, err := db.Set("gamma", json.RawMessage(`"three"`))
	if err != nil {
		t.Fatalf("Set gamma after fork: %v", err)
	}
	cells, err := db.All(AllOptions{})
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	wantIDs := []string{genesisID, string(alphaRef), string(betaRef), db.order[3], string(gammaRef)}
	wantKinds := []string{genesisKind, kvSetKind, kvSetKind, forkKind, kvSetKind}
	if len(cells) != len(wantIDs) {
		t.Fatalf("All count = %d, want %d records across branches: %+v", len(cells), len(wantIDs), cells)
	}
	for index := range wantIDs {
		if cells[index].ID != wantIDs[index] || cells[index].Kind != wantKinds[index] {
			t.Fatalf("All cell %d = %s/%s, want %s/%s", index, cells[index].ID, cells[index].Kind, wantIDs[index], wantKinds[index])
		}
	}
}

func TestShouldAllLeafPathOnlyAfterFork_FR002(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	alphaRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if _, err := db.Set("beta", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	if err := db.Fork(alphaRef, nil); err != nil {
		t.Fatalf("Fork at alpha: %v", err)
	}
	if _, err := db.Set("gamma", json.RawMessage(`"three"`)); err != nil {
		t.Fatalf("Set gamma after fork: %v", err)
	}
	cells, err := db.All(AllOptions{LeafPathOnly: true})
	if err != nil {
		t.Fatalf("All leaf path: %v", err)
	}
	if len(cells) != 3 {
		t.Fatalf("All leaf-path count = %d, want 3 ancestors: %+v", len(cells), cells)
	}
	wantKinds := []string{genesisKind, kvSetKind, kvSetKind}
	for index := range wantKinds {
		if cells[index].Kind != wantKinds[index] {
			t.Fatalf("All leaf-path cell %d kind = %q, want %q", index, cells[index].Kind, wantKinds[index])
		}
	}
	if string(cells[2].Payload) != `{"key":"gamma","value":"three"}` {
		t.Fatalf("last leaf-path payload = %s, want gamma set", cells[2].Payload)
	}
}

func TestShouldAllExcludeConsumedUnlessIncluded_FR003(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	alphaRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if _, err := db.Set("beta", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	if _, err := db.Consume(alphaRef); err != nil {
		t.Fatalf("Consume alpha: %v", err)
	}
	cells, err := db.All(AllOptions{})
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	for _, cell := range cells {
		if cell.ID == string(alphaRef) {
			t.Fatalf("All default included consumed alpha cell %s", alphaRef)
		}
	}
	if len(cells) != 3 {
		t.Fatalf("All default count = %d, want 3 without consumed alpha: %+v", len(cells), cells)
	}
	includedCells, err := db.All(AllOptions{LeafPathOnly: true, IncludeConsumed: true})
	if err != nil {
		t.Fatalf("All included leaf path: %v", err)
	}
	foundConsumed := false
	for _, cell := range includedCells {
		if cell.ID == string(alphaRef) {
			foundConsumed = true
		}
	}
	if !foundConsumed {
		t.Fatalf("All include-consumed leaf path missed alpha cell %s: %+v", alphaRef, includedCells)
	}
}

func TestShouldAllPrefixAcrossBranches_FR004(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	firstRef, err := db.Set("todo:1", json.RawMessage(`"a"`))
	if err != nil {
		t.Fatalf("Set todo:1: %v", err)
	}
	if _, err := db.Set("todo:2", json.RawMessage(`"b"`)); err != nil {
		t.Fatalf("Set todo:2: %v", err)
	}
	if err := db.Fork(firstRef, nil); err != nil {
		t.Fatalf("Fork at todo:1: %v", err)
	}
	if _, err := db.Set("todo:3", json.RawMessage(`"c"`)); err != nil {
		t.Fatalf("Set todo:3 after fork: %v", err)
	}
	cells, err := db.All(AllOptions{Prefix: "todo:"})
	if err != nil {
		t.Fatalf("All prefix across branches: %v", err)
	}
	if len(cells) != 3 {
		t.Fatalf("All prefix count = %d, want 3 todo cells across branches: %+v", len(cells), cells)
	}
	leafCells, err := db.All(AllOptions{Prefix: "todo:", LeafPathOnly: true})
	if err != nil {
		t.Fatalf("All prefix leaf path: %v", err)
	}
	if len(leafCells) != 2 {
		t.Fatalf("All prefix leaf-path count = %d, want 2 todo cells on branch: %+v", len(leafCells), leafCells)
	}
	if string(leafCells[1].Payload) != `{"key":"todo:3","value":"c"}` {
		t.Fatalf("last leaf-path prefix payload = %s, want todo:3 set", leafCells[1].Payload)
	}
}

func TestShouldAllIncludeConsumedAcrossBranchesAndIsolateReturnedCells_FR003(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	alphaRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	betaRef, err := db.Set("beta", json.RawMessage(`"two"`))
	if err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	if err := db.Fork(alphaRef, nil); err != nil {
		t.Fatalf("Fork at alpha: %v", err)
	}
	if _, err := db.Consume(betaRef); err != nil {
		t.Fatalf("Consume branch beta: %v", err)
	}
	cells, err := db.All(AllOptions{IncludeConsumed: true})
	if err != nil {
		t.Fatalf("All include-consumed across branches: %v", err)
	}
	foundConsumed := false
	for _, cell := range cells {
		if cell.ID == string(betaRef) {
			foundConsumed = true
			cell.Payload[0] = 'X'
		}
	}
	if !foundConsumed {
		t.Fatalf("All include-consumed across branches missed beta cell %s: %+v", betaRef, cells)
	}
	againCells, err := db.All(AllOptions{IncludeConsumed: true})
	if err != nil {
		t.Fatalf("All again after caller mutation: %v", err)
	}
	for _, cell := range againCells {
		if cell.ID == string(betaRef) && string(cell.Payload) != `{"key":"beta","value":"two"}` {
			t.Fatalf("beta payload after caller mutation = %s, want original set payload", cell.Payload)
		}
	}
}
