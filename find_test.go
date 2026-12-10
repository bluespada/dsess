package dsess

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestFindTextRanksMatchingCellFirst_FR022(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("doc:1", json.RawMessage(`{"title":"gardening notes","body":"tomatoes and basil"}`)); err != nil {
		t.Fatalf("Set doc:1: %v", err)
	}
	if _, err := db.Set("doc:2", json.RawMessage(`{"title":"shipping dsess","body":"ship the small store today"}`)); err != nil {
		t.Fatalf("Set doc:2: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "ship"})
	if err != nil {
		t.Fatalf("Find text: %v", err)
	}
	if len(hits) == 0 {
		t.Fatal("Find text returned no hits")
	}
	value, ok, err := db.Get("doc:2", GetOptions{})
	if err != nil || !ok {
		t.Fatalf("Get doc:2 = %s, %v, %v", value, ok, err)
	}
	if string(hits[0].Cell.Payload) == "" || hits[0].Score <= 0 {
		t.Fatalf("top hit malformed: %+v", hits[0])
	}
	foundTop := false
	for _, hit := range hits {
		var payload kvSetPayload
		if unmarshalErr := json.Unmarshal(hit.Cell.Payload, &payload); unmarshalErr == nil && payload.Key == "doc:2" && hit.Ref == hits[0].Ref {
			foundTop = true
		}
	}
	if !foundTop {
		t.Fatal("top text hit is not doc:2")
	}
}

func TestFindPrefixReturnsLatestPerKey_FR023(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("todo:1", json.RawMessage(`"old"`)); err != nil {
		t.Fatalf("Set todo:1 old: %v", err)
	}
	if _, err := db.Set("todo:1", json.RawMessage(`"new"`)); err != nil {
		t.Fatalf("Set todo:1 new: %v", err)
	}
	if _, err := db.Set("todo:2", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set todo:2: %v", err)
	}
	if _, err := db.Set("note:1", json.RawMessage(`"x"`)); err != nil {
		t.Fatalf("Set note:1: %v", err)
	}
	if _, err := db.Delete("todo:2"); err != nil {
		t.Fatalf("Delete todo:2: %v", err)
	}
	hits, err := db.Find(FindQuery{Prefix: "todo:"})
	if err != nil {
		t.Fatalf("Find prefix: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("prefix hit count = %d, want 1 latest live key", len(hits))
	}
	var payload kvSetPayload
	if err := json.Unmarshal(hits[0].Cell.Payload, &payload); err != nil {
		t.Fatalf("parse hit payload: %v", err)
	}
	if payload.Key != "todo:1" || string(payload.Value) != `"new"` {
		t.Fatalf("prefix hit = %s %s, want todo:1 new", payload.Key, payload.Value)
	}
}

func TestFindKindFilter_FR024(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "note", Version: 1, Prototype: struct {
			Text string `json:"text"`
		}{}, Verify: func(cell *Cell) error {
			if cell.Kind != "note" {
				return errors.New("kind mismatch")
			}
			return nil
		}},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Append("note", json.RawMessage(`{"text":"hello branch"}`)); err != nil {
		t.Fatalf("Append note: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"v"`)); err != nil {
		t.Fatalf("Set k: %v", err)
	}
	hits, err := db.Find(FindQuery{Kind: "note"})
	if err != nil {
		t.Fatalf("Find kind: %v", err)
	}
	if len(hits) != 1 || hits[0].Cell.Kind != "note" {
		t.Fatalf("kind hits = %+v, want one note cell", hits)
	}
}

func TestFindLeafPathScopeExcludesSibling_FR022(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	beforeRef, err := db.Set("branch:base", json.RawMessage(`"base"`))
	if err != nil {
		t.Fatalf("Set base: %v", err)
	}
	if _, err := db.Set("branch:old", json.RawMessage(`{"title":"zebraunique old branch"}`)); err != nil {
		t.Fatalf("Set old branch: %v", err)
	}
	if err := db.Rewind(beforeRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if _, err := db.Set("branch:new", json.RawMessage(`"current"`)); err != nil {
		t.Fatalf("Set new branch: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "zebraunique"})
	if err != nil {
		t.Fatalf("Find text: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("Find on leaf path returned sibling-only hits: %+v", hits)
	}
}

func TestShouldNotResurrectDeletedKeyWhenFindingByPrefixAndKind_FR023_FR024(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("k:gone", json.RawMessage(`"v1"`)); err != nil {
		t.Fatalf("Set k:gone: %v", err)
	}
	if _, err := db.Delete("k:gone"); err != nil {
		t.Fatalf("Delete k:gone: %v", err)
	}
	if _, err := db.Set("k:live", json.RawMessage(`"v2"`)); err != nil {
		t.Fatalf("Set k:live: %v", err)
	}
	hits, err := db.Find(FindQuery{Prefix: "k:", Kind: "kv.set"})
	if err != nil {
		t.Fatalf("Find prefix and kind: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("prefix and kind hit count = %d, want 1 live key", len(hits))
	}
	var payload kvSetPayload
	if err := json.Unmarshal(hits[0].Cell.Payload, &payload); err != nil {
		t.Fatalf("parse hit payload: %v", err)
	}
	if payload.Key != "k:live" || string(payload.Value) != `"v2"` {
		t.Fatalf("hit = %s %s, want k:live v2", payload.Key, payload.Value)
	}
}

func TestShouldExcludeGenesisWhenFindingByText_FR022(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("doc", json.RawMessage(`{"title":"hello world"}`)); err != nil {
		t.Fatalf("Set doc: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "format"})
	if err != nil {
		t.Fatalf("Find text format: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("Find text format returned %d hits, want 0", len(hits))
	}
	hits, err = db.Find(FindQuery{Text: "hello"})
	if err != nil {
		t.Fatalf("Find text hello: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("Find text hello returned %d hits, want 1", len(hits))
	}
}
