package dsess

import (
	"encoding/json"
	"testing"
	"time"
)

func TestShouldReturnEmptyDigestWhenCellIsNil_FR007(t *testing.T) {
	if gotDigest := ComputeCellHash(nil); gotDigest != "" {
		t.Fatalf("ComputeCellHash(nil) = %q, want empty digest", gotDigest)
	}
}

func TestShouldDifferWhenIDParentBoundaryShifts_FR007(t *testing.T) {
	abCell := &Cell{
		ID:        "ab",
		ParentID:  "c",
		Seq:       1,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
	}
	aCell := &Cell{
		ID:        "a",
		ParentID:  "bc",
		Seq:       1,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
	}
	abDigest := ComputeCellHash(abCell)
	aDigest := ComputeCellHash(aCell)
	const abDigestLiteral = "863d4fd46d92aac4b3d92b4d083b2b4304bae11c20f0d9409741d1d7692455e9"
	const aDigestLiteral = "a36f15fd6851eac062b651baa826f0bba4981cf8006fd3bfdb570c70ff584cce"
	if abDigest != abDigestLiteral {
		t.Fatalf("ab/c cell digest = %q, want pinned %q", abDigest, abDigestLiteral)
	}
	if aDigest != aDigestLiteral {
		t.Fatalf("a/bc cell digest = %q, want pinned %q", aDigest, aDigestLiteral)
	}
	if aDigest == abDigest {
		t.Fatalf("ID/parent boundary shift kept digest %q", aDigest)
	}
}

func TestShouldDifferWhenDepsBoundaryShifts_FR007(t *testing.T) {
	abDepsCell := &Cell{
		ID:        "boundary-cell",
		ParentID:  "",
		Seq:       2,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"ab", "c"},
	}
	aDepsCell := &Cell{
		ID:        "boundary-cell",
		ParentID:  "",
		Seq:       2,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"a", "bc"},
	}
	abDigest := ComputeCellHash(abDepsCell)
	aDigest := ComputeCellHash(aDepsCell)
	const abDigestLiteral = "e55b5f98151de2e8826ad9833ef41773c58cb8e2e17fff438b1d6f828d87052b"
	const aDigestLiteral = "041e84b00ba7831cd386971427337c40a5f9af93797328c8aa03e45752107c0d"
	if abDigest != abDigestLiteral {
		t.Fatalf("deps [ab c] digest = %q, want pinned %q", abDigest, abDigestLiteral)
	}
	if aDigest != aDigestLiteral {
		t.Fatalf("deps [a bc] digest = %q, want pinned %q", aDigest, aDigestLiteral)
	}
	if aDigest == abDigest {
		t.Fatalf("deps boundary shift kept digest %q", aDigest)
	}
}

func TestShouldDifferWhenRefMovesFromDepsToConsumes_FR007(t *testing.T) {
	depCell := &Cell{
		ID:        "role-cell",
		ParentID:  "",
		Seq:       3,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"ref-one"},
	}
	consumeCell := &Cell{
		ID:        "role-cell",
		ParentID:  "",
		Seq:       3,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Consumes:  []Ref{"ref-one"},
	}
	depDigest := ComputeCellHash(depCell)
	consumeDigest := ComputeCellHash(consumeCell)
	const depDigestLiteral = "eefd619e07a8fdf60489ec7cc9faf3c2297051163c7a85ec3750573140e28987"
	const consumeDigestLiteral = "d8c76ece1e22077e79ab1d6cb6882391ae492f10c09ef92fc574acad5d79e156"
	if depDigest != depDigestLiteral {
		t.Fatalf("dep ref digest = %q, want pinned %q", depDigest, depDigestLiteral)
	}
	if consumeDigest != consumeDigestLiteral {
		t.Fatalf("consume ref digest = %q, want pinned %q", consumeDigest, consumeDigestLiteral)
	}
	if consumeDigest == depDigest {
		t.Fatalf("moving ref from deps to consumes kept digest %q", consumeDigest)
	}
}

func TestShouldDifferWhenDepsOrderChanges_FR007(t *testing.T) {
	abCell := &Cell{
		ID:        "order-cell",
		ParentID:  "",
		Seq:       4,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"dep-a", "dep-b"},
	}
	baCell := &Cell{
		ID:        "order-cell",
		ParentID:  "",
		Seq:       4,
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"dep-b", "dep-a"},
	}
	abDigest := ComputeCellHash(abCell)
	baDigest := ComputeCellHash(baCell)
	const abDigestLiteral = "7dba3a052f168292af0c44c16d4e1da9a0b66aa77761b5f89c5bb607a7c5967d"
	const baDigestLiteral = "b230c7beff58a01748472b20845a9ea7c568808d9399698084e17f77ce785db9"
	if abDigest != abDigestLiteral {
		t.Fatalf("deps [dep-a dep-b] digest = %q, want pinned %q", abDigest, abDigestLiteral)
	}
	if baDigest != baDigestLiteral {
		t.Fatalf("deps [dep-b dep-a] digest = %q, want pinned %q", baDigest, baDigestLiteral)
	}
	if baDigest == abDigest {
		t.Fatalf("deps order change kept digest %q", baDigest)
	}
}

func TestShouldDifferWhenSeqChanges_FR007(t *testing.T) {
	seqSevenCell := fixedGoldenCellForHashTest()
	seqEightCell := fixedGoldenCellForHashTest()
	seqEightCell.Seq = 8
	seqSevenDigest := ComputeCellHash(seqSevenCell)
	seqEightDigest := ComputeCellHash(seqEightCell)
	const seqSevenLiteral = "da5db601e4a1456d25ee6fe4255285bee96f656e5861e39fe9a26c11ab382e6c"
	const seqEightLiteral = "84bc22b34082836c0d89584a0e98d969ac8884ef5f6b8553cbf68a19f838d94c"
	if seqSevenDigest != seqSevenLiteral {
		t.Fatalf("seq 7 digest = %q, want pinned %q", seqSevenDigest, seqSevenLiteral)
	}
	if seqEightDigest != seqEightLiteral {
		t.Fatalf("seq 8 digest = %q, want pinned %q", seqEightDigest, seqEightLiteral)
	}
	if seqEightDigest == seqSevenDigest {
		t.Fatalf("seq change kept digest %q", seqEightDigest)
	}
}

func TestShouldDifferWhenTimestampChanges_FR007(t *testing.T) {
	epochCell := fixedGoldenCellForHashTest()
	nanosCell := fixedGoldenCellForHashTest()
	nanosCell.Timestamp = time.Unix(0, 1).UTC()
	epochDigest := ComputeCellHash(epochCell)
	nanosDigest := ComputeCellHash(nanosCell)
	const epochLiteral = "da5db601e4a1456d25ee6fe4255285bee96f656e5861e39fe9a26c11ab382e6c"
	const nanosLiteral = "b67b58226ea2e40bf36bda2344876a30f80b0abb14a3e78491fa4ee2c2d41fd9"
	if epochDigest != epochLiteral {
		t.Fatalf("epoch digest = %q, want pinned %q", epochDigest, epochLiteral)
	}
	if nanosDigest != nanosLiteral {
		t.Fatalf("epoch+1ns digest = %q, want pinned %q", nanosDigest, nanosLiteral)
	}
	if nanosDigest == epochDigest {
		t.Fatalf("timestamp change kept digest %q", nanosDigest)
	}
}

func TestShouldHashSpacedPayloadExactlyWhenPayloadSpacingDiffers_FR007(t *testing.T) {
	compactCell := fixedGoldenCellForHashTest()
	spacedCell := fixedGoldenCellForHashTest()
	spacedCell.Payload = json.RawMessage(`{"key": "alpha", "value": 1}`)
	compactDigest := ComputeCellHash(compactCell)
	spacedDigest := ComputeCellHash(spacedCell)
	const compactLiteral = "da5db601e4a1456d25ee6fe4255285bee96f656e5861e39fe9a26c11ab382e6c"
	const spacedLiteral = "212fe9a4f1db218d58b3d6c368c9fd792300a606f2bb7bc7d57430d78b22823d"
	if compactDigest != compactLiteral {
		t.Fatalf("compact payload digest = %q, want pinned %q", compactDigest, compactLiteral)
	}
	if spacedDigest != spacedLiteral {
		t.Fatalf("spaced payload digest = %q, want pinned %q", spacedDigest, spacedLiteral)
	}
	if spacedDigest == compactDigest {
		t.Fatalf("payload spacing change kept digest %q", spacedDigest)
	}
}

func TestShouldRecordFormatTwoWhenGenesisCellCreated_FR008(t *testing.T) {
	genesisCell, err := createGenesisCell(2049, 16777216, 16777216, mustCanonicalizeBuiltinSetForTest(t).stored)
	if err != nil {
		t.Fatalf("createGenesisCell: %v", err)
	}
	var payload struct {
		Format    int   `json:"format"`
		SealCells int   `json:"sealCells"`
		SealBytes int64 `json:"sealBytes"`
	}
	if err := json.Unmarshal(genesisCell.Payload, &payload); err != nil {
		t.Fatalf("unmarshal genesis payload: %v", err)
	}
	if payload.Format != 3 {
		t.Fatalf("genesis format = %d, want 3", payload.Format)
	}
	if payload.SealCells != 2049 {
		t.Fatalf("genesis sealCells = %d, want 2049", payload.SealCells)
	}
	if payload.SealBytes != 16777216 {
		t.Fatalf("genesis sealBytes = %d, want 16777216", payload.SealBytes)
	}
}
