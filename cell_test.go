package dsess

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

func TestComputeCellHashMatchesGoldenVector_FR007(t *testing.T) {
	fixedCell := &Cell{
		ID:        "0123456789abcdef0123456789abcdef",
		ParentID:  "fedcba9876543210fedcba9876543210",
		Seq:       7,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"key":"alpha","value":1}`),
	}
	hashState := sha256.New()
	hashState.Write([]byte("dsess-cell-v1\x00"))
	hashState.Write([]byte(fixedCell.ID))
	hashState.Write([]byte(fixedCell.ParentID))
	hashState.Write([]byte(strconv.FormatInt(fixedCell.Seq, 10)))
	hashState.Write([]byte(fixedCell.Timestamp.Format(time.RFC3339Nano)))
	hashState.Write([]byte(fixedCell.Kind))
	hashState.Write(fixedCell.Payload)
	expectedDigest := hex.EncodeToString(hashState.Sum(nil))
	const goldenDigest = "98a7308ca92945c8ee89f9b42ccc1bd2bacc4b6d2386634877005ead944b4c3f"
	if expectedDigest != goldenDigest {
		t.Fatalf("layout digest = %q, want golden %q", expectedDigest, goldenDigest)
	}
	if gotDigest := ComputeCellHash(fixedCell); gotDigest != goldenDigest {
		t.Fatalf("ComputeCellHash = %q, want golden %q", gotDigest, goldenDigest)
	}
	spacedCell := &Cell{
		ID:        fixedCell.ID,
		ParentID:  fixedCell.ParentID,
		Seq:       fixedCell.Seq,
		Timestamp: fixedCell.Timestamp,
		Kind:      fixedCell.Kind,
		Payload:   json.RawMessage(`{"key": "alpha", "value": 1}`),
	}
	if gotDigest := ComputeCellHash(spacedCell); gotDigest == goldenDigest {
		t.Fatalf("ComputeCellHash re-encoded spaced payload to golden digest %q", gotDigest)
	}
}

func TestCellJSONRoundTripPreservesPayloadBytes_FR010(t *testing.T) {
	originalCell := &Cell{
		ID:        "0123456789abcdef0123456789abcdef",
		ParentID:  "fedcba9876543210fedcba9876543210",
		Seq:       3,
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
