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
		Seq:       "1",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
	}
	aCell := &Cell{
		ID:        "a",
		ParentID:  "bc",
		Seq:       "1",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
	}
	abDigest := ComputeCellHash(abCell)
	aDigest := ComputeCellHash(aCell)
	const abDigestLiteral = "02592b4ab707d5482fb3803f5807858a68a4047f2fa312f1d0408e1c6b4092c2"
	const aDigestLiteral = "e13fb7e0d0f76af8cf98315a720544545737e8c66c543a456d0d0607983d2bfd"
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
		Seq:       "2",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"ab", "c"},
	}
	aDepsCell := &Cell{
		ID:        "boundary-cell",
		ParentID:  "",
		Seq:       "2",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"a", "bc"},
	}
	abDigest := ComputeCellHash(abDepsCell)
	aDigest := ComputeCellHash(aDepsCell)
	const abDigestLiteral = "4f01e040491ba957cfaa8c91b6fcaab054169cba6d3f298971ffd9c53a691973"
	const aDigestLiteral = "baa67a8d0ee847824f6ef024cd0158e8a6480bc4c3df7abc7d4e148496778bfb"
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
		Seq:       "3",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"ref-one"},
	}
	consumeCell := &Cell{
		ID:        "role-cell",
		ParentID:  "",
		Seq:       "3",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Consumes:  []Ref{"ref-one"},
	}
	depDigest := ComputeCellHash(depCell)
	consumeDigest := ComputeCellHash(consumeCell)
	const depDigestLiteral = "27e6d67aa9cd1db5f7ee5f1c9b166674bf288cf864b67a0e7a24eeb963466a8d"
	const consumeDigestLiteral = "f07531b3de07d5322e7a388b1dc7a6de83030512f5fae8c0a86e26db5866b1b2"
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
		Seq:       "4",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"dep-a", "dep-b"},
	}
	baCell := &Cell{
		ID:        "order-cell",
		ParentID:  "",
		Seq:       "4",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"k":1}`),
		Deps:      []Ref{"dep-b", "dep-a"},
	}
	abDigest := ComputeCellHash(abCell)
	baDigest := ComputeCellHash(baCell)
	const abDigestLiteral = "091c161c65323fd0f51932a5185851a1ef2a1a0ae5fef57ad26feb667c00ad78"
	const baDigestLiteral = "a09ec2b1305b3b70ea4778c5c7e7eef5fac4fbbfb2b57820abe3e6f53ebdcf47"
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

func TestShouldDifferWhenPrevHashChanges_FR007(t *testing.T) {
	zeroPrevCell := fixedGoldenCellForHashTest()
	zeroPrevCell.PrevHash = zeroSeqHash
	altPrevCell := fixedGoldenCellForHashTest()
	altPrevCell.PrevHash = "1111111111111111111111111111111111111111111111111111111111111111"
	zeroPrevDigest := ComputeCellHash(zeroPrevCell)
	altPrevDigest := ComputeCellHash(altPrevCell)
	const zeroPrevLiteral = "4099a30789110fb17c76049e227127694465898d7e9bb87a62c28964ab616cdb"
	const altPrevLiteral = "3fdcf813b2e77b1123a57d9bce611c60dc8a67d082045466b5f0e3753ffd2b15"
	if zeroPrevDigest != zeroPrevLiteral {
		t.Fatalf("zero prev-hash digest = %q, want pinned %q", zeroPrevDigest, zeroPrevLiteral)
	}
	if altPrevDigest != altPrevLiteral {
		t.Fatalf("alt prev-hash digest = %q, want pinned %q", altPrevDigest, altPrevLiteral)
	}
	if altPrevDigest == zeroPrevDigest {
		t.Fatalf("prev-hash change kept digest %q", altPrevDigest)
	}
}

func TestShouldDifferWhenTimestampChanges_FR007(t *testing.T) {
	epochCell := fixedGoldenCellForHashTest()
	nanosCell := fixedGoldenCellForHashTest()
	nanosCell.Timestamp = time.Unix(0, 1).UTC()
	epochDigest := ComputeCellHash(epochCell)
	nanosDigest := ComputeCellHash(nanosCell)
	const epochLiteral = "48250e0c169a3e801e4d07d0b2fb179c978003231f88012415350dc9f8d23674"
	const nanosLiteral = "0e0a7ac942b5d71c29a49280e453a90ceaa4cc42f5349dadb97dab13e5b64269"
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
	const compactLiteral = "48250e0c169a3e801e4d07d0b2fb179c978003231f88012415350dc9f8d23674"
	const spacedLiteral = "c725aa67a7191c46e5b0179f356eecb2ec00e768d6dae687dbbf4bf56d92499d"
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

func TestShouldRecordFormatFourWhenGenesisCellCreated_FR008(t *testing.T) {
	genesisCell, err := createGenesisCell(2049, 16777216, 16777216, mustCanonicalizeBuiltinSetForTest(t).stored, false)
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
	if payload.Format != 4 {
		t.Fatalf("genesis format = %d, want 4", payload.Format)
	}
	if payload.SealCells != 2049 {
		t.Fatalf("genesis sealCells = %d, want 2049", payload.SealCells)
	}
	if payload.SealBytes != 16777216 {
		t.Fatalf("genesis sealBytes = %d, want 16777216", payload.SealBytes)
	}
}
