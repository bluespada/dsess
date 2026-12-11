package dsess

import (
	"encoding/json"
	"testing"
	"time"
)

func fixedGoldenCellForHashTest() *Cell {
	return &Cell{
		ID:        "0123456789abcdef0123456789abcdef",
		ParentID:  "fedcba9876543210fedcba9876543210",
		Seq:       "7",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"key":"alpha","value":1}`),
	}
}

func TestShouldMatchGoldenVectorWhenCellMatchesFixedVector_FR007(t *testing.T) {
	fixedCell := fixedGoldenCellForHashTest()
	const goldenDigest = "48250e0c169a3e801e4d07d0b2fb179c978003231f88012415350dc9f8d23674"
	if gotDigest := ComputeCellHash(fixedCell); gotDigest != goldenDigest {
		t.Fatalf("ComputeCellHash = %q, want golden %q", gotDigest, goldenDigest)
	}
}

func TestCellJSONRoundTripPreservesPayloadBytes_FR010(t *testing.T) {
	originalCell := &Cell{
		ID:        "0123456789abcdef0123456789abcdef",
		ParentID:  "fedcba9876543210fedcba9876543210",
		Seq:       "3",
		Timestamp: time.Date(2026, 12, 10, 1, 2, 3, 0, time.UTC),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"z":1,"a":"alpha"}`),
		Deps:      []Ref{"dep-one"},
		Consumes:  []Ref{"consume-one"},
	}
	originalCell.ContentHash = ComputeCellHash(originalCell)
	cellBytes, err := json.Marshal(originalCell)
	if err != nil {
		t.Fatalf("marshal cell: %v", err)
	}
	var roundTrippedCell Cell
	if err := json.Unmarshal(cellBytes, &roundTrippedCell); err != nil {
		t.Fatalf("unmarshal cell: %v", err)
	}
	if string(roundTrippedCell.Payload) != string(originalCell.Payload) {
		t.Fatalf("round trip payload = %q, want %q", string(roundTrippedCell.Payload), string(originalCell.Payload))
	}
	if roundTrippedCell.ContentHash != originalCell.ContentHash {
		t.Fatalf("round trip content hash = %q, want %q", roundTrippedCell.ContentHash, originalCell.ContentHash)
	}
	if gotDigest := ComputeCellHash(&roundTrippedCell); gotDigest != originalCell.ContentHash {
		t.Fatalf("round trip recomputed digest = %q, want %q", gotDigest, originalCell.ContentHash)
	}
	if roundTrippedCell.ID != originalCell.ID || roundTrippedCell.ParentID != originalCell.ParentID || roundTrippedCell.Seq != originalCell.Seq || roundTrippedCell.Kind != originalCell.Kind {
		t.Fatalf("round trip cell = %+v, want envelope of %+v", roundTrippedCell, originalCell)
	}
}
