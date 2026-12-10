package dsess

import (
	"encoding/json"
	"math"
	"testing"
)

func TestShouldScoreDuplicateQueryTermsTwice_FR022(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	firstRef, err := db.appendOneInternal(kvSetKind, json.RawMessage(`{"key":"a","value":"alpha alpha beta"}`))
	if err != nil {
		t.Fatalf("append first: %v", err)
	}
	secondRef, err := db.appendOneInternal(kvSetKind, json.RawMessage(`{"key":"b","value":"alpha gamma delta epsilon zeta eta theta"}`))
	if err != nil {
		t.Fatalf("append second: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "alpha alpha"})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("hit count = %d, want 2", len(hits))
	}
	if hits[0].Ref != firstRef {
		t.Fatalf("first hit ref = %s, want %s", hits[0].Ref, firstRef)
	}
	if hits[1].Ref != secondRef {
		t.Fatalf("second hit ref = %s, want %s", hits[1].Ref, secondRef)
	}
	if math.Abs(hits[0].Score-0.5393041007686724) > 0.000001 {
		t.Fatalf("first score = %v, want 0.5393041007686724", hits[0].Score)
	}
	if math.Abs(hits[1].Score-0.3308102473787218) > 0.000001 {
		t.Fatalf("second score = %v, want 0.3308102473787218", hits[1].Score)
	}
}

func TestShouldReturnOneHitWhenLimitIsOne_FR022(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("doc:1", json.RawMessage(`{"title":"alpha one"}`)); err != nil {
		t.Fatalf("Set doc:1: %v", err)
	}
	if _, err := db.Set("doc:2", json.RawMessage(`{"title":"alpha two"}`)); err != nil {
		t.Fatalf("Set doc:2: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "alpha", Limit: 1})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hit count = %d, want 1", len(hits))
	}
}

func TestShouldReturnAllHitsWhenLimitIsZero_FR022(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("doc:1", json.RawMessage(`{"title":"alpha one"}`)); err != nil {
		t.Fatalf("Set doc:1: %v", err)
	}
	if _, err := db.Set("doc:2", json.RawMessage(`{"title":"alpha two"}`)); err != nil {
		t.Fatalf("Set doc:2: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "alpha", Limit: 0})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("hit count = %d, want 2", len(hits))
	}
}

func TestShouldRestrictTextHitsByPrefixWhenBothSet_FR022_FR023(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("alpha:1", json.RawMessage(`{"title":"sharedterm here"}`)); err != nil {
		t.Fatalf("Set alpha:1: %v", err)
	}
	if _, err := db.Set("beta:1", json.RawMessage(`{"title":"sharedterm there"}`)); err != nil {
		t.Fatalf("Set beta:1: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "sharedterm", Prefix: "alpha:"})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hit count = %d, want 1", len(hits))
	}
	var payload kvSetPayload
	if err := json.Unmarshal(hits[0].Cell.Payload, &payload); err != nil {
		t.Fatalf("parse hit payload: %v", err)
	}
	if payload.Key != "alpha:1" {
		t.Fatalf("hit key = %q, want alpha:1", payload.Key)
	}
}

func TestShouldIsolateFindHitMutation_FR010(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("doc:1", json.RawMessage(`{"title":"alpha only"}`)); err != nil {
		t.Fatalf("Set doc:1: %v", err)
	}
	firstHits, err := db.Find(FindQuery{Text: "alpha"})
	if err != nil {
		t.Fatalf("first Find: %v", err)
	}
	if len(firstHits) != 1 {
		t.Fatalf("first hit count = %d, want 1", len(firstHits))
	}
	firstHits[0].Cell.Payload[0] = 'X'
	secondHits, err := db.Find(FindQuery{Text: "alpha"})
	if err != nil {
		t.Fatalf("second Find: %v", err)
	}
	if len(secondHits) != 1 {
		t.Fatalf("second hit count = %d, want 1", len(secondHits))
	}
	wantPayload := `{"key":"doc:1","value":{"title":"alpha only"}}`
	if string(secondHits[0].Cell.Payload) != wantPayload {
		t.Fatalf("payload after caller mutation = %s, want %s", secondHits[0].Cell.Payload, wantPayload)
	}
}

func TestShouldReturnNoHitsWhenTextMatchesNoCell_FR022(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("doc:1", json.RawMessage(`{"title":"alpha only"}`)); err != nil {
		t.Fatalf("Set doc:1: %v", err)
	}
	hits, err := db.Find(FindQuery{Text: "zzznomatch"})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("hit count = %d, want 0", len(hits))
	}
}
