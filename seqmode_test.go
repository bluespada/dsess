package dsess

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShouldAssignDecimalSeqWithoutHashesWhenHashDisabled_FR001_FR002_FR004(t *testing.T) {
	db, err := OpenMemory(&Options{DisableHash: true})
	if err != nil {
		t.Fatalf("OpenMemory numeric: %v", err)
	}
	defer db.Close()
	genesisCell := db.byID[db.leaf]
	if genesisCell.Seq != "0" || genesisCell.PrevHash != "" || genesisCell.ContentHash != "" {
		t.Fatalf("numeric genesis seq/prev/hash = %q/%q/%q, want \"0\"/empty/empty", genesisCell.Seq, genesisCell.PrevHash, genesisCell.ContentHash)
	}
	firstRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	secondRef, err := db.Set("beta", json.RawMessage(`"two"`))
	if err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	firstCell := db.byID[string(firstRef)]
	secondCell := db.byID[string(secondRef)]
	if firstCell.Seq != "1" || firstCell.PrevHash != "" || firstCell.ContentHash != "" {
		t.Fatalf("first numeric cell seq/prev/hash = %q/%q/%q, want \"1\"/empty/empty", firstCell.Seq, firstCell.PrevHash, firstCell.ContentHash)
	}
	if secondCell.Seq != "2" || secondCell.PrevHash != "" || secondCell.ContentHash != "" {
		t.Fatalf("second numeric cell seq/prev/hash = %q/%q/%q, want \"2\"/empty/empty", secondCell.Seq, secondCell.PrevHash, secondCell.ContentHash)
	}
	value, ok, err := db.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha = %s, %v, %v, want \"one\"", value, ok, err)
	}
}

func TestShouldChainHashSeqFromZeroGenesisWhenHashEnabled_FR002_FR003_FR009(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory hash: %v", err)
	}
	defer db.Close()
	genesisCell := db.byID[db.leaf]
	if genesisCell.PrevHash != strings.Repeat("0", 64) {
		t.Fatalf("genesis prev-hash = %q, want zero hash", genesisCell.PrevHash)
	}
	if genesisCell.Seq != genesisCell.ContentHash || len(genesisCell.Seq) != 64 {
		t.Fatalf("genesis seq = %q, want 64-char seq equal to content hash %q", genesisCell.Seq, genesisCell.ContentHash)
	}
	firstRef, err := db.Set("a", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set a: %v", err)
	}
	secondRef, err := db.Set("b", json.RawMessage(`2`))
	if err != nil {
		t.Fatalf("Set b: %v", err)
	}
	firstCell := db.byID[string(firstRef)]
	secondCell := db.byID[string(secondRef)]
	if firstCell.PrevHash != genesisCell.Seq || firstCell.Seq != firstCell.ContentHash {
		t.Fatalf("first hash cell prev/seq = %q/%q, want link to genesis seq and seq equal to content hash", firstCell.PrevHash, firstCell.Seq)
	}
	if secondCell.PrevHash != firstCell.Seq || secondCell.Seq != secondCell.ContentHash {
		t.Fatalf("second hash cell prev/seq = %q/%q, want link to first seq and seq equal to content hash", secondCell.PrevHash, secondCell.Seq)
	}
}

func TestShouldChainBatchCellsInHashMode_FR009(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
		Text string `json:"text"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	genesisSeq := db.byID[db.leaf].Seq
	refs, err := db.AppendBatch([]CellInput{
		{Kind: "note", Payload: json.RawMessage(`{"text":"a"}`)},
		{Kind: "note", Payload: json.RawMessage(`{"text":"b"}`)},
	})
	if err != nil {
		t.Fatalf("AppendBatch: %v", err)
	}
	firstCell := db.byID[string(refs[0])]
	secondCell := db.byID[string(refs[1])]
	if firstCell.PrevHash != genesisSeq {
		t.Fatalf("batch first prev-hash = %q, want genesis seq %q", firstCell.PrevHash, genesisSeq)
	}
	if secondCell.PrevHash != firstCell.Seq {
		t.Fatalf("batch second prev-hash = %q, want first seq %q", secondCell.PrevHash, firstCell.Seq)
	}
}

func TestShouldRejectReopenWithOtherHashMode_FR006(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	beforeSnapshot := snapshotStoreFilesForTest(t, storeDir)
	if _, err := Open(storeDir, nil); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("Open numeric store in hash mode error = %v, want ErrKindGenesisMismatch", err)
	}
	afterSnapshot := snapshotStoreFilesForTest(t, storeDir)
	if len(afterSnapshot) != len(beforeSnapshot) {
		t.Fatalf("store file count after rejected open = %d, want %d", len(afterSnapshot), len(beforeSnapshot))
	}
	for path, content := range beforeSnapshot {
		if afterSnapshot[path] != content {
			t.Fatalf("store file %s changed after rejected open", path)
		}
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha after numeric reopen = %s, %v, %v, want \"one\"", value, ok, err)
	}
}

func TestShouldRejectHashStoreReopenInNumericMode_FR006(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := Open(storeDir, &Options{DisableHash: true}); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("Open hash store in numeric mode error = %v, want ErrKindGenesisMismatch", err)
	}
}

func TestShouldFailOpenWhenHashModeCellPayloadTampered_FR007(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	content, err := os.ReadFile(activePath)
	if err != nil {
		t.Fatalf("read active segment: %v", err)
	}
	tampered := bytes.Replace(content, []byte(`"one"`), []byte(`"two"`), 1)
	if bytes.Equal(tampered, content) {
		t.Fatal("tamper replacement did not change active segment")
	}
	if err := os.WriteFile(activePath, tampered, 0o600); err != nil {
		t.Fatalf("write tampered active segment: %v", err)
	}
	if _, err := Open(storeDir, nil); !errors.Is(err, ErrCorruptStore) {
		t.Fatalf("Open tampered hash store error = %v, want ErrCorruptStore", err)
	}
}

func TestShouldLoadTamperedNumericModePayloadWithoutHashError_FR008(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	content, err := os.ReadFile(activePath)
	if err != nil {
		t.Fatalf("read active segment: %v", err)
	}
	tampered := bytes.Replace(content, []byte(`"one"`), []byte(`"two"`), 1)
	if bytes.Equal(tampered, content) {
		t.Fatal("tamper replacement did not change active segment")
	}
	if err := os.WriteFile(activePath, tampered, 0o600); err != nil {
		t.Fatalf("write tampered active segment: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"two"` {
		t.Fatalf("Get tampered alpha = %s, %v, %v, want tampered \"two\"", value, ok, err)
	}
}

func TestShouldSealNumericTrailerWithEmptyHashFields_FR011(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	segmentName := firstSegmentFileForTest(t, storeDir)
	segmentBytes, err := os.ReadFile(filepath.Join(storeDir, "segments", segmentName))
	if err != nil {
		t.Fatalf("read sealed segment: %v", err)
	}
	lines := splitNonEmptyLines(segmentBytes)
	var trailer segmentTrailer
	if err := json.Unmarshal(lines[len(lines)-1], &trailer); err != nil {
		t.Fatalf("parse trailer: %v", err)
	}
	if trailer.SeqLo != "0" || trailer.SeqHi != "1" || trailer.MerkleRoot != "" || trailer.PrevSeal != "" {
		t.Fatalf("numeric trailer = %+v, want seqLo 0 seqHi 1 with empty hash fields", trailer)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(storeDir, "MANIFEST-000001.jsonl"))
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	if bytes.Contains(manifestBytes, []byte(`"merkleRoot"`)) {
		t.Fatalf("numeric MANIFEST contains a merkleRoot field: %s", manifestBytes)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha after numeric sealed reopen = %s, %v, %v, want \"one\"", value, ok, err)
	}
}

func TestShouldRejectAppendAfterNumericCeilingCell_FR010(t *testing.T) {
	db, err := OpenMemory(&Options{DisableHash: true})
	if err != nil {
		t.Fatalf("OpenMemory numeric: %v", err)
	}
	defer db.Close()
	db.nextSeq = math.MaxInt64
	ceilingRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set at ceiling: %v", err)
	}
	ceilingCell := db.byID[string(ceilingRef)]
	if ceilingCell.Seq != "9223372036854775807" {
		t.Fatalf("ceiling cell seq = %q, want max int64 decimal", ceilingCell.Seq)
	}
	leafBefore := db.leaf
	orderBefore := len(db.order)
	if _, err := db.Set("beta", json.RawMessage(`"two"`)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Set past ceiling error = %v, want ErrInvalidInput", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed after ceiling rejection leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment at ceiling: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("second SealActiveSegment at ceiling: %v", err)
	}
	if db.activeStartSeq != uint64(math.MaxInt64)+1 {
		t.Fatalf("activeStartSeq after ceiling seals = %d, want max int64 plus one", db.activeStartSeq)
	}
	if len(db.order) != orderBefore {
		t.Fatalf("order changed after ceiling seals = %d, want %d", len(db.order), orderBefore)
	}
}

func TestShouldRejectBatchCrossingNumericCeiling_FR010(t *testing.T) {
	db, err := OpenMemory(&Options{DisableHash: true, Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
		Text string `json:"text"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory numeric: %v", err)
	}
	defer db.Close()
	db.nextSeq = math.MaxInt64 - 1
	leafBefore := db.leaf
	_, err = db.AppendBatch([]CellInput{
		{Kind: "note", Payload: json.RawMessage(`{"text":"a"}`)},
		{Kind: "note", Payload: json.RawMessage(`{"text":"b"}`)},
		{Kind: "note", Payload: json.RawMessage(`{"text":"c"}`)},
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("AppendBatch crossing ceiling error = %v, want ErrInvalidInput", err)
	}
	if db.leaf != leafBefore || len(db.order) != 1 {
		t.Fatalf("state changed after batch ceiling rejection leaf=%q order=%d, want genesis leaf and 1", db.leaf, len(db.order))
	}
}

func TestShouldAppendInHashModeAtInternalCeiling_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	genesisID := db.leaf
	db.nextSeq = math.MaxInt64
	firstRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set in hash mode at internal ceiling: %v", err)
	}
	secondRef, err := db.Set("beta", json.RawMessage(`"two"`))
	if err != nil {
		t.Fatalf("second Set in hash mode past internal ceiling: %v", err)
	}
	firstCell := db.byID[string(firstRef)]
	secondCell := db.byID[string(secondRef)]
	if firstCell == nil || len(firstCell.Seq) != 64 || firstCell.Seq != firstCell.ContentHash {
		t.Fatalf("hash mode ceiling cell = %+v, want 64-char seq equal to content hash", firstCell)
	}
	if db.posByID[firstCell.ID] != uint64(math.MaxInt64) {
		t.Fatalf("first ceiling position = %d, want max int64", db.posByID[firstCell.ID])
	}
	if db.posByID[secondCell.ID] != uint64(math.MaxInt64)+1 {
		t.Fatalf("second ceiling position = %d, want max int64 plus one", db.posByID[secondCell.ID])
	}
	cells, err := db.All(AllOptions{})
	if err != nil {
		t.Fatalf("All hash ceiling: %v", err)
	}
	wantIDs := []string{genesisID, string(firstRef), string(secondRef)}
	if len(cells) != len(wantIDs) {
		t.Fatalf("All hash ceiling count = %d, want %d", len(cells), len(wantIDs))
	}
	for index := range wantIDs {
		if cells[index].ID != wantIDs[index] {
			t.Fatalf("All hash ceiling cell %d = %s, want %s", index, cells[index].ID, wantIDs[index])
		}
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment hash ceiling: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close hash ceiling store: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("beta", GetOptions{})
	if err != nil || !ok || string(value) != `"two"` {
		t.Fatalf("Get beta after hash ceiling reopen = %s, %v, %v, want \"two\"", value, ok, err)
	}
}

func TestShouldValidateNumericGenesisContracts_FR014(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := ValidateGenesisContracts(storeDir, nil); err != nil {
		t.Fatalf("ValidateGenesisContracts numeric store: %v", err)
	}
}

func TestShouldForkInNumericModeWithStringFromSeq_FR012(t *testing.T) {
	db, err := OpenMemory(&Options{DisableHash: true, Contracts: []Contract{{Name: "alpha.kind", Version: 1, Prototype: struct {
		Text string `json:"text"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory numeric: %v", err)
	}
	defer db.Close()
	alphaRef, err := db.Append("alpha.kind", json.RawMessage(`{"text":"a"}`))
	if err != nil {
		t.Fatalf("Append alpha.kind: %v", err)
	}
	if err := db.ForkLeaf(nil); err != nil {
		t.Fatalf("ForkLeaf numeric: %v", err)
	}
	forkCell := db.byID[db.order[len(db.order)-1]]
	if forkCell == nil || forkCell.Kind != forkKind || forkCell.Seq != "2" {
		t.Fatalf("fork cell = %+v, want fork kind at seq \"2\"", forkCell)
	}
	var payload forkPayload
	if err := json.Unmarshal(forkCell.Payload, &payload); err != nil {
		t.Fatalf("unmarshal fork payload: %v", err)
	}
	if payload.FromRef != string(alphaRef) || payload.FromSeq != "1" {
		t.Fatalf("fork source = %q/%q, want alpha ref and seq \"1\"", payload.FromRef, payload.FromSeq)
	}
	if _, err := db.Append("alpha.kind", json.RawMessage(`{"text":"b"}`)); err != nil {
		t.Fatalf("Append after numeric fork: %v", err)
	}
}

type numericForkAlphaV1Payload struct {
	Text string `json:"text"`
}

type numericForkAlphaV2Payload struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
}

func tamperNumericActiveSegmentForTest(t *testing.T, storeDir string, from string, to string) {
	t.Helper()
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	content, err := os.ReadFile(activePath)
	if err != nil {
		t.Fatalf("read active segment: %v", err)
	}
	tampered := bytes.Replace(content, []byte(from), []byte(to), 1)
	if bytes.Equal(tampered, content) {
		t.Fatalf("tamper replacement %q did not change active segment", from)
	}
	if err := os.WriteFile(activePath, tampered, 0o600); err != nil {
		t.Fatalf("write tampered active segment: %v", err)
	}
}

func TestShouldRejectNumericCellWithNonCanonicalSeq_FR008(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	tamperNumericActiveSegmentForTest(t, storeDir, `"seq":"1"`, `"seq":"01"`)
	if _, err := Open(storeDir, &Options{DisableHash: true}); !errors.Is(err, ErrCorruptStore) {
		t.Fatalf("Open numeric non-canonical seq error = %v, want ErrCorruptStore", err)
	}
}

func TestShouldRejectNumericCellWithHashField_FR008(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	tamperNumericActiveSegmentForTest(t, storeDir, `"seq":"0"`, `"seq":"0","prevHash":"abc"`)
	if _, err := Open(storeDir, &Options{DisableHash: true}); !errors.Is(err, ErrCorruptStore) {
		t.Fatalf("Open numeric hash-field error = %v, want ErrCorruptStore", err)
	}
}

func TestShouldLoadNumericSealedSegmentWithTamperedPrevSeal_FR011(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment numeric: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	segmentName := firstSegmentFileForTest(t, storeDir)
	segmentPath := filepath.Join(storeDir, "segments", segmentName)
	content, err := os.ReadFile(segmentPath)
	if err != nil {
		t.Fatalf("read sealed segment: %v", err)
	}
	tampered := bytes.Replace(content, []byte(`"prevSeal":""`), []byte(`"prevSeal":"bogus"`), 1)
	if bytes.Equal(tampered, content) {
		t.Fatal("prevSeal tamper did not change sealed segment")
	}
	if err := os.WriteFile(segmentPath, tampered, 0o600); err != nil {
		t.Fatalf("write tampered sealed segment: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{DisableHash: true})
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha after numeric prev-seal tamper = %s, %v, %v, want \"one\"", value, ok, err)
	}
}

func TestShouldChainHashForkCellToPreForkTip_FR003(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
		Text string `json:"text"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory hash: %v", err)
	}
	defer db.Close()
	firstRef, err := db.Append("note", json.RawMessage(`{"text":"a"}`))
	if err != nil {
		t.Fatalf("Append first note: %v", err)
	}
	secondRef, err := db.Append("note", json.RawMessage(`{"text":"b"}`))
	if err != nil {
		t.Fatalf("Append second note: %v", err)
	}
	if err := db.Fork(firstRef, nil); err != nil {
		t.Fatalf("Fork at first note: %v", err)
	}
	forkCell := db.byID[db.order[len(db.order)-1]]
	secondCell := db.byID[string(secondRef)]
	if forkCell.Kind != forkKind || forkCell.PrevHash != secondCell.Seq {
		t.Fatalf("fork cell kind/prev-hash = %q/%q, want fork kind chained to pre-fork tip seq %q", forkCell.Kind, forkCell.PrevHash, secondCell.Seq)
	}
}

func TestShouldForkWithReplacementContractsInNumericModeAndReopen_FR012(t *testing.T) {
	storeDir := t.TempDir()
	originalContracts := []Contract{{Name: "alpha.kind", Version: 1, Prototype: numericForkAlphaV1Payload{}}}
	db := openDurableDBForTest(t, storeDir, &Options{DisableHash: true, Contracts: originalContracts})
	if _, err := db.Append("alpha.kind", json.RawMessage(`{"text":"a"}`)); err != nil {
		t.Fatalf("Append alpha v1: %v", err)
	}
	replacementContracts := []Contract{{Name: "alpha.kind", Version: 2, Prototype: numericForkAlphaV2Payload{}}}
	if err := db.ForkLeaf(replacementContracts); err != nil {
		t.Fatalf("ForkLeaf replacement numeric: %v", err)
	}
	if _, err := db.Append("alpha.kind", json.RawMessage(`{"text":"b","count":2}`)); err != nil {
		t.Fatalf("Append alpha v2 after fork: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close numeric fork store: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{DisableHash: true, Contracts: replacementContracts})
	defer reopenedDB.Close()
	leafCell := reopenedDB.byID[reopenedDB.leaf]
	if leafCell == nil || !strings.Contains(string(leafCell.Payload), `"count":2`) {
		t.Fatalf("reopened numeric leaf = %+v, want alpha v2 payload with count 2", leafCell)
	}
}
