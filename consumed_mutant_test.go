package dsess

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestShouldReportAbsentWhenOnlySetIsConsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	setRef, err := db.Set("k", json.RawMessage(`"only"`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := db.Consume(setRef); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{})
	if err != nil || ok || string(value) != "" {
		t.Fatalf("Get default = %s, %v, %v, want absent with no value", value, ok, err)
	}
}

func TestShouldReturnConsumedLatestSetWhenGetIncludesConsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("k", json.RawMessage(`"old"`)); err != nil {
		t.Fatalf("Set old: %v", err)
	}
	newRef, err := db.Set("k", json.RawMessage(`"new"`))
	if err != nil {
		t.Fatalf("Set new: %v", err)
	}
	if _, err := db.Consume(newRef); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{IncludeConsumed: true})
	if err != nil || !ok || string(value) != `"new"` {
		t.Fatalf("Get include consumed = %s, %v, %v, want new", value, ok, err)
	}
}

func TestShouldResurfaceOlderSetWhenLatestSetIsConsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("k", json.RawMessage(`"old"`)); err != nil {
		t.Fatalf("Set old: %v", err)
	}
	newRef, err := db.Set("k", json.RawMessage(`"new"`))
	if err != nil {
		t.Fatalf("Set new: %v", err)
	}
	if _, err := db.Consume(newRef); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{})
	if err != nil || !ok || string(value) != `"old"` {
		t.Fatalf("Get default = %s, %v, %v, want old", value, ok, err)
	}
}

func TestShouldResurfaceSetWhenDeleteCellIsConsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("k", json.RawMessage(`"alive"`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	deleteRef, err := db.Delete("k")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := db.Consume(deleteRef); err != nil {
		t.Fatalf("Consume delete: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{})
	if err != nil || !ok || string(value) != `"alive"` {
		t.Fatalf("Get default = %s, %v, %v, want alive", value, ok, err)
	}
}

func TestShouldReportDeletedWhenGetIncludesConsumedAndDeleteIsUnconsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("k", json.RawMessage(`"alive"`)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := db.Delete("k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{IncludeConsumed: true})
	if err != nil || ok || string(value) != "" {
		t.Fatalf("Get include consumed = %s, %v, %v, want absent", value, ok, err)
	}
}

func TestShouldExcludeConsumedTextHitWhenFindOmitsIncludeConsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	setRef, err := db.Set("doc:1", json.RawMessage(`{"title":"zebraunique consumed"}`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := db.Consume(setRef); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "zebraunique"})
	if err != nil {
		t.Fatalf("Find text: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("Find text hits = %d, want 0 excluding consumed hit", len(hits))
	}
}

func TestShouldIncludeConsumedTextHitWhenFindSetsIncludeConsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	setRef, err := db.Set("doc:1", json.RawMessage(`{"title":"zebraunique consumed"}`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := db.Consume(setRef); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "zebraunique", IncludeConsumed: true})
	if err != nil {
		t.Fatalf("Find text: %v", err)
	}
	if len(hits) != 1 || hits[0].Ref != setRef {
		t.Fatalf("Find text hits = %+v, want only consumed set %s", hits, setRef)
	}
}

func TestShouldReturnLatestUnconsumedByPrefixWhenFindOmitsIncludeConsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("todo:1", json.RawMessage(`"old"`)); err != nil {
		t.Fatalf("Set old: %v", err)
	}
	newRef, err := db.Set("todo:1", json.RawMessage(`"new"`))
	if err != nil {
		t.Fatalf("Set new: %v", err)
	}
	if _, err := db.Consume(newRef); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	hits, err := db.Find(FindQuery{Prefix: "todo:"})
	if err != nil {
		t.Fatalf("Find prefix: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("Find prefix hits = %d, want 1 latest unconsumed hit", len(hits))
	}
	var payload kvSetPayload
	if err := json.Unmarshal(hits[0].Cell.Payload, &payload); err != nil {
		t.Fatalf("parse hit payload: %v", err)
	}
	if payload.Key != "todo:1" || string(payload.Value) != `"old"` {
		t.Fatalf("Find prefix hit = %s %s, want todo:1 old", payload.Key, payload.Value)
	}
}

func TestShouldReturnLatestOverallByPrefixWhenFindSetsIncludeConsumed_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("todo:1", json.RawMessage(`"old"`)); err != nil {
		t.Fatalf("Set old: %v", err)
	}
	newRef, err := db.Set("todo:1", json.RawMessage(`"new"`))
	if err != nil {
		t.Fatalf("Set new: %v", err)
	}
	if _, err := db.Consume(newRef); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	hits, err := db.Find(FindQuery{Prefix: "todo:", IncludeConsumed: true})
	if err != nil {
		t.Fatalf("Find prefix: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("Find prefix hits = %d, want 1 latest overall hit", len(hits))
	}
	var payload kvSetPayload
	if err := json.Unmarshal(hits[0].Cell.Payload, &payload); err != nil {
		t.Fatalf("parse hit payload: %v", err)
	}
	if payload.Key != "todo:1" || string(payload.Value) != `"new"` {
		t.Fatalf("Find prefix hit = %s %s, want todo:1 new", payload.Key, payload.Value)
	}
}

func TestShouldExcludeConsumedCellWhenFindFiltersByKind_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	setRef, err := db.Set("k", json.RawMessage(`"v"`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := db.Consume(setRef); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	hits, err := db.Find(FindQuery{Kind: "kv.set"})
	if err != nil {
		t.Fatalf("Find kind: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("Find kind hits = %d, want 0 excluding consumed cell", len(hits))
	}
}

func TestShouldRejectGetWhenDBClosedForBothOptionForms_FR016(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, _, err = db.Get("k", GetOptions{})
	if err == nil || !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Get default on closed DB error = %v, want db is closed", err)
	}
	_, _, err = db.Get("k", GetOptions{IncludeConsumed: true})
	if err == nil || !errors.Is(err, ErrDBClosed) {
		t.Fatalf("Get include consumed on closed DB error = %v, want db is closed", err)
	}
}
