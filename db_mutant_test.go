package dsess

import (
	"encoding/json"
	"sync"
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
	_, _, err = db.Get("k")
	if err == nil || err.Error() != "db is closed" {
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
	if err == nil || err.Error() != "db is closed" {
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
	if err == nil || err.Error() != "db is closed" {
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
	if err == nil || err.Error() != "db is closed" {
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
	if err == nil || err.Error() != "db is closed" {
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
	_, ok, err := db.Get("k")
	if err != nil || ok {
		t.Fatalf("Get k at genesis = %v, %v, want absent", ok, err)
	}
}

func TestShouldHandleConcurrentSetsWhenKeysDiffer_FR002(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	var waitGroup sync.WaitGroup
	waitGroup.Add(3)
	go func() {
		defer waitGroup.Done()
		db.Set("alpha", json.RawMessage(`"a"`))
	}()
	go func() {
		defer waitGroup.Done()
		db.Set("beta", json.RawMessage(`"b"`))
	}()
	go func() {
		defer waitGroup.Done()
		db.Set("gamma", json.RawMessage(`"g"`))
	}()
	waitGroup.Wait()
	alphaValue, alphaOK, alphaErr := db.Get("alpha")
	if alphaErr != nil || !alphaOK || string(alphaValue) != `"a"` {
		t.Fatalf("Get alpha = %s, %v, %v", alphaValue, alphaOK, alphaErr)
	}
	betaValue, betaOK, betaErr := db.Get("beta")
	if betaErr != nil || !betaOK || string(betaValue) != `"b"` {
		t.Fatalf("Get beta = %s, %v, %v", betaValue, betaOK, betaErr)
	}
	gammaValue, gammaOK, gammaErr := db.Get("gamma")
	if gammaErr != nil || !gammaOK || string(gammaValue) != `"g"` {
		t.Fatalf("Get gamma = %s, %v, %v", gammaValue, gammaOK, gammaErr)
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
