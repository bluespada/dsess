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
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes)
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot", Gen: 1}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	genesisCell, err := createGenesisCell(defaultSealCells, defaultSealBytes)
	if err != nil {
		t.Fatalf("create genesis: %v", err)
	}
	orphanCell := &Cell{
		ID:          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ParentID:    "missingparent0000000000000000",
		Seq:         1,
		Timestamp:   time.Now().UTC(),
		Kind:        kvSetKind,
		Payload:     json.RawMessage(`{"k":"a","v":1}`),
		ContentHash: "",
	}
	orphanCell.ContentHash = ComputeCellHash(orphanCell)
	activeContent := joinLinesForTest(t, genesisCell, orphanCell)
	if err := os.WriteFile(activeSegmentPathForTest(storeDir, 0), activeContent, 0o600); err != nil {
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
	seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes)
	if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot", Gen: 1}); err != nil {
		t.Fatalf("append manifest snapshot: %v", err)
	}
	if err := os.WriteFile(activeSegmentPathForTest(storeDir, 0), []byte("partial"), 0o600); err != nil {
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
