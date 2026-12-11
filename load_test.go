package dsess

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadQuarantinesOrphanCell_FR031(t *testing.T) {
	storeDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storeDir, "segments"), 0o755); err != nil {
		t.Fatalf("mkdir segments: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storeDir, "active"), 0o755); err != nil {
		t.Fatalf("mkdir active: %v", err)
	}
	if err := writeCurrentPointer(storeDir); err != nil {
		t.Fatalf("write CURRENT: %v", err)
	}
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, defaultMaxPayloadBytes, false, mustCanonicalizeBuiltinSetForTest(t))
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot"}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	genesisCell, err := createGenesisCell(defaultSealCells, defaultSealBytes, defaultMaxPayloadBytes, mustCanonicalizeBuiltinSetForTest(t).stored, false)
	if err != nil {
		t.Fatalf("create genesis: %v", err)
	}
	orphanCell := &Cell{
		ID:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ParentID:  "missingparent0000000000000000",
		PrevHash:  genesisCell.Seq,
		Timestamp: time.Now().UTC(),
		Kind:      kvSetKind,
		Payload:   json.RawMessage(`{"key":"a","value":1}`),
	}
	reassignStagedCellHashForTest(orphanCell)
	activeContent := joinLinesForTest(t, genesisCell, orphanCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	if db.leaf != genesisCell.ID {
		t.Fatalf("leaf = %q, want genesis %q", db.leaf, genesisCell.ID)
	}
	if _, exists := db.byID[orphanCell.ID]; exists {
		t.Fatal("orphan cell entered the live index")
	}
	if len(db.quarantined) != 1 {
		t.Fatalf("quarantined count = %d, want 1", len(db.quarantined))
	}
}

func TestLoadQuarantinedOrphanLeavesGenesisUnconsumed_FR031(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell := buildGenesisForLoadTest(t)
	orphanCell := buildStagedCellForTest(t, genesisCell, `{"key":"orphan","value":1}`)
	orphanCell.ParentID = "missingparent0000000000000000"
	orphanCell.Consumes = []Ref{Ref(genesisCell.ID)}
	reassignStagedCellHashForTest(orphanCell)
	activeContent := joinLinesForTest(t, genesisCell, orphanCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	if len(db.quarantined) != 1 {
		t.Fatalf("quarantined count = %d, want 1 orphan", len(db.quarantined))
	}
	if db.consumed[genesisCell.ID] {
		t.Fatal("quarantined orphan consumed the genesis cell")
	}
	cells, err := db.All(AllOptions{})
	if err != nil {
		t.Fatalf("All after quarantined orphan: %v", err)
	}
	foundGenesis := false
	for _, cell := range cells {
		if cell.ID == genesisCell.ID {
			foundGenesis = true
		}
	}
	if !foundGenesis {
		t.Fatalf("All default missed unconsumed genesis cell %s: %+v", genesisCell.ID, cells)
	}
}

func TestLoadRecoversIncompleteFreshInit_FR001(t *testing.T) {
	storeDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storeDir, "segments"), 0o755); err != nil {
		t.Fatalf("mkdir segments: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storeDir, "active"), 0o755); err != nil {
		t.Fatalf("mkdir active: %v", err)
	}
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, defaultMaxPayloadBytes, false, mustCanonicalizeBuiltinSetForTest(t))
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot"}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), []byte("partial"), 0o600); err != nil {
		t.Fatalf("write partial active segment: %v", err)
	}
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	genesisCell := db.byID[db.leaf]
	if genesisCell == nil || db.posByID[genesisCell.ID] != 0 || genesisCell.Kind != genesisKind {
		t.Fatalf("leaf after incomplete init recovery = %+v, want fresh genesis", genesisCell)
	}
	if len(db.order) != 1 {
		t.Fatalf("cell count after recovery = %d, want 1", len(db.order))
	}
}

func TestLoadRejectsCellWithUnresolvedDep_FR013(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell := buildGenesisForLoadTest(t)
	depCell := buildStagedCellForTest(t, genesisCell, `{"key":"b","value":2}`)
	depCell.Deps = []Ref{"missing00000000000000000000000000"}
	reassignStagedCellHashForTest(depCell)
	activeContent := joinLinesForTest(t, genesisCell, depCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with unresolved dep succeeded, want error")
	}
}

func TestLoadRejectsDoubleConsumedRef_FR014(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell := buildGenesisForLoadTest(t)
	firstCell := buildStagedCellForTest(t, genesisCell, `{"key":"b","value":2}`)
	firstCell.Consumes = []Ref{Ref(genesisCell.ID)}
	reassignStagedCellHashForTest(firstCell)
	secondCell := buildStagedCellForTest(t, firstCell, `{"key":"c","value":3}`)
	secondCell.Consumes = []Ref{Ref(genesisCell.ID)}
	reassignStagedCellHashForTest(secondCell)
	activeContent := joinLinesForTest(t, genesisCell, firstCell, secondCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with double-consumed ref succeeded, want error")
	}
}

func buildHandmadeStoreForLoadTest(t *testing.T) string {
	t.Helper()
	storeDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storeDir, "segments"), 0o755); err != nil {
		t.Fatalf("mkdir segments: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storeDir, "active"), 0o755); err != nil {
		t.Fatalf("mkdir active: %v", err)
	}
	if err := writeCurrentPointer(storeDir); err != nil {
		t.Fatalf("write CURRENT: %v", err)
	}
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, defaultMaxPayloadBytes, false, mustCanonicalizeBuiltinSetForTest(t))
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot"}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	return storeDir
}

func buildGenesisForLoadTest(t *testing.T) *Cell {
	t.Helper()
	genesisCell, err := createGenesisCell(defaultSealCells, defaultSealBytes, defaultMaxPayloadBytes, mustCanonicalizeBuiltinSetForTest(t).stored, false)
	if err != nil {
		t.Fatalf("create genesis: %v", err)
	}
	return genesisCell
}

func buildHandmadeStoreForTest(t *testing.T) string {
	t.Helper()
	storeDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storeDir, "segments"), 0o755); err != nil {
		t.Fatalf("mkdir segments: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storeDir, "active"), 0o755); err != nil {
		t.Fatalf("mkdir active: %v", err)
	}
	if err := writeCurrentPointer(storeDir); err != nil {
		t.Fatalf("write CURRENT: %v", err)
	}
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, defaultMaxPayloadBytes, false, mustCanonicalizeBuiltinSetForTest(t))
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot"}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	return storeDir
}

func joinLinesForTest(t *testing.T, cells ...*Cell) []byte {
	t.Helper()
	var content []byte
	for _, cell := range cells {
		line, err := marshalCellLineBytes(cell)
		if err != nil {
			t.Fatalf("marshal cell %s: %v", cell.ID, err)
		}
		content = append(content, line...)
		markerLine, err := marshalCommitMarker([]string{cell.ID})
		if err != nil {
			t.Fatalf("marshal marker: %v", err)
		}
		content = append(content, markerLine...)
	}
	return content
}

func TestShouldRejectDuplicateDepCellWhenLoadingActiveSegment_FR013(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	targetRef, err := db.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	craftedID, err := generateCellID()
	if err != nil {
		t.Fatalf("generate cell id: %v", err)
	}
	duplicateDepCell := &Cell{
		ID:        craftedID,
		ParentID:  db.leaf,
		PrevHash:  db.tipHash,
		Timestamp: time.Now().UTC(),
		Kind:      kvSetKind,
		Payload:   json.RawMessage(`{"key":"dup","value":1}`),
		Deps:      []Ref{targetRef, targetRef},
	}
	reassignStagedCellHashForTest(duplicateDepCell)
	craftedLines := joinLinesForTest(t, duplicateDepCell)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	appendRawBytesForTest(t, findSingleActiveSegmentPathForTest(t, storeDir), craftedLines)
	if _, err := Open(storeDir, nil); !errors.Is(err, ErrCorruptStore) {
		t.Fatalf("Open with duplicate dep cell error = %v, want ErrCorruptStore", err)
	}
}

func TestShouldRejectReopenWithDifferentPayloadLimit_FR004_FR005_FR006(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{MaxPayloadBytes: 1000})
	if _, err := db.Set("k", json.RawMessage(`1`)); err != nil {
		t.Fatalf("Set k: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	beforeSnapshot := snapshotStoreFilesForTest(t, storeDir)
	_, err := Open(storeDir, &Options{MaxPayloadBytes: 2000})
	if !errors.Is(err, ErrPayloadLimitMismatch) {
		t.Fatalf("Open mismatched limit error = %v, want ErrPayloadLimitMismatch", err)
	}
	if errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("Open mismatched limit error = %v, must differ from ErrKindGenesisMismatch", err)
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
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{MaxPayloadBytes: 1000})
	defer reopenedDB.Close()
}

func TestShouldLoadCellAbovePayloadLimitWhenOpening_FR015(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell, err := createGenesisCell(defaultSealCells, defaultSealBytes, 10, mustCanonicalizeBuiltinSetForTest(t).stored, false)
	if err != nil {
		t.Fatalf("create genesis: %v", err)
	}
	bigPayload := `{"key":"big","value":"` + strings.Repeat("a", 64) + `"}`
	bigCell := buildStagedCellForTest(t, genesisCell, bigPayload)
	activeContent := joinLinesForTest(t, genesisCell, bigCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	db, err := Open(storeDir, &Options{MaxPayloadBytes: 10})
	if err != nil {
		t.Fatalf("Open store with oversized historical cell: %v", err)
	}
	defer db.Close()
	value, ok, err := db.Get("big", GetOptions{})
	if err != nil || !ok || string(value) != `"`+strings.Repeat("a", 64)+`"` {
		t.Fatalf("Get big = %s, %v, %v", value, ok, err)
	}
}

func TestShouldRejectFormat2GenesisWhenOpening_FR007(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell, err := createGenesisCell(defaultSealCells, defaultSealBytes, defaultMaxPayloadBytes, mustCanonicalizeBuiltinSetForTest(t).stored, false)
	if err != nil {
		t.Fatalf("create genesis: %v", err)
	}
	var payload genesisPayload
	if err := json.Unmarshal(genesisCell.Payload, &payload); err != nil {
		t.Fatalf("parse genesis payload: %v", err)
	}
	payload.Format = 2
	payload.MaxPayloadBytes = 0
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal format 2 genesis payload: %v", err)
	}
	genesisCell.Payload = payloadBytes
	reassignStagedCellHashForTest(genesisCell)
	activeContent := joinLinesForTest(t, genesisCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "LOCK"), nil, 0o600); err != nil {
		t.Fatalf("write LOCK: %v", err)
	}
	beforeSnapshot := snapshotStoreFilesForTest(t, storeDir)
	if _, err := Open(storeDir, nil); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("Open format 2 genesis error = %v, want ErrKindGenesisMismatch", err)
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
}
