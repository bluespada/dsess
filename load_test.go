package dsess

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, mustCanonicalizeBuiltinSetForTest(t))
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot"}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	genesisCell, err := createGenesisCell(defaultSealCells, defaultSealBytes, mustCanonicalizeBuiltinSetForTest(t).stored)
	if err != nil {
		t.Fatalf("create genesis: %v", err)
	}
	orphanCell := &Cell{
		ID:          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ParentID:    "missingparent0000000000000000",
		Seq:         1,
		Timestamp:   time.Now().UTC(),
		Kind:        kvSetKind,
		Payload:     json.RawMessage(`{"key":"a","value":1}`),
		ContentHash: "",
	}
	orphanCell.ContentHash = ComputeCellHash(orphanCell)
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

func TestLoadRecoversIncompleteFreshInit_FR001(t *testing.T) {
	storeDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storeDir, "segments"), 0o755); err != nil {
		t.Fatalf("mkdir segments: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storeDir, "active"), 0o755); err != nil {
		t.Fatalf("mkdir active: %v", err)
	}
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, mustCanonicalizeBuiltinSetForTest(t))
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot"}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), []byte("partial"), 0o600); err != nil {
		t.Fatalf("write partial active segment: %v", err)
	}
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	genesisCell := db.byID[db.leaf]
	if genesisCell == nil || genesisCell.Seq != 0 || genesisCell.Kind != genesisKind {
		t.Fatalf("leaf after incomplete init recovery = %+v, want fresh genesis", genesisCell)
	}
	if len(db.order) != 1 {
		t.Fatalf("cell count after recovery = %d, want 1", len(db.order))
	}
}

func TestLoadRejectsCellWithUnresolvedDep_FR013(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell := buildGenesisForLoadTest(t)
	depCell := buildStagedCellForTest(t, Ref(genesisCell.ID), 1, `{"key":"b","value":2}`)
	depCell.Deps = []Ref{"missing00000000000000000000000000"}
	depCell.ContentHash = ComputeCellHash(depCell)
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
	firstCell := buildStagedCellForTest(t, Ref(genesisCell.ID), 1, `{"key":"b","value":2}`)
	firstCell.Consumes = []Ref{Ref(genesisCell.ID)}
	firstCell.ContentHash = ComputeCellHash(firstCell)
	secondCell := buildStagedCellForTest(t, Ref(firstCell.ID), 2, `{"key":"c","value":3}`)
	secondCell.Consumes = []Ref{Ref(genesisCell.ID)}
	secondCell.ContentHash = ComputeCellHash(secondCell)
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
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, mustCanonicalizeBuiltinSetForTest(t))
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot"}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	return storeDir
}

func buildGenesisForLoadTest(t *testing.T) *Cell {
	t.Helper()
	genesisCell, err := createGenesisCell(defaultSealCells, defaultSealBytes, mustCanonicalizeBuiltinSetForTest(t).stored)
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
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, mustCanonicalizeBuiltinSetForTest(t))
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
