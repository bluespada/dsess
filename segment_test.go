package dsess

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealActiveSegmentWritesTrailerManifestAndIndex_FR006_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"k":"a","v":1}`)
	appendKVSetCell(t, db, `{"k":"b","v":2}`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if len(db.segments) != 1 {
		t.Fatalf("segment count = %d, want 1", len(db.segments))
	}
	record := db.segments[0]
	segmentBytes, err := os.ReadFile(filepath.Join(storeDir, "segments", record.file))
	if err != nil {
		t.Fatalf("read segment: %v", err)
	}
	lines := splitNonEmptyLines(segmentBytes)
	if len(lines) != 4 {
		t.Fatalf("segment line count = %d, want 4", len(lines))
	}
	var trailer segmentTrailer
	if err := json.Unmarshal(lines[len(lines)-1], &trailer); err != nil {
		t.Fatalf("parse trailer: %v", err)
	}
	if trailer.Type != "seal" || trailer.Cells != 3 || trailer.MerkleRoot != record.root || trailer.PrevSeal != "" {
		t.Fatalf("unexpected trailer: %+v", trailer)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(storeDir, "MANIFEST-000001.jsonl"))
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	if !bytes.Contains(manifestBytes, []byte(record.root)) {
		t.Fatal("MANIFEST does not contain the segment root")
	}
	idxBytes, err := os.ReadFile(filepath.Join(storeDir, "segments", strings.TrimSuffix(record.file, ".jsonl")+".idx.jsonl"))
	if err != nil {
		t.Fatalf("read idx: %v", err)
	}
	if len(splitNonEmptyLines(idxBytes)) != 3 {
		t.Fatalf("idx line count = %d, want 3", len(splitNonEmptyLines(idxBytes)))
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("second SealActiveSegment: %v", err)
	}
	if len(db.segments) != 1 {
		t.Fatalf("segment count after empty seal = %d, want 1", len(db.segments))
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestSealThenAppendSurvivesReopen_FR006(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"k":"before","v":1}`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	afterRef := appendKVSetCell(t, db, `{"k":"after","v":2}`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	cell, exists := reopenedDB.byID[string(afterRef)]
	if !exists {
		t.Fatalf("post-seal cell %s missing after reopen", afterRef)
	}
	if string(cell.Payload) != `{"k":"after","v":2}` {
		t.Fatalf("post-seal payload = %s", cell.Payload)
	}
}

func TestOpenDetectsTamperedSealedLine_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"k":"a","v":1}`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	record := db.segments[0]
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	segmentPath := filepath.Join(storeDir, "segments", record.file)
	segmentBytes, err := os.ReadFile(segmentPath)
	if err != nil {
		t.Fatalf("read segment: %v", err)
	}
	flipAt := bytes.Index(segmentBytes, []byte(`"v":1`))
	if flipAt < 0 {
		t.Fatalf("payload marker not found in segment %s", segmentBytes)
	}
	segmentBytes[flipAt+4] = '9'
	if err := os.WriteFile(segmentPath, segmentBytes, 0o600); err != nil {
		t.Fatalf("rewrite segment: %v", err)
	}
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with tampered sealed line succeeded, want error")
	}
}
