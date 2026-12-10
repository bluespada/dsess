package dsess

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func countSegmentFilesForTest(t *testing.T, storeDir string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(storeDir, "segments"))
	if err != nil {
		t.Fatalf("read segments directory: %v", err)
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasPrefix(entry.Name(), "seg-") {
			count++
		}
	}
	return count
}

func firstSegmentFileForTest(t *testing.T, storeDir string) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(storeDir, "segments"))
	if err != nil {
		t.Fatalf("read segments directory: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "seg-") {
			return entry.Name()
		}
	}
	t.Fatal("no segment file found")
	return ""
}

func TestSealActiveSegmentWritesTrailerAndManifest_FR006_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"k":"a","v":1}`)
	appendKVSetCell(t, db, `{"k":"b","v":2}`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if countSegmentFilesForTest(t, storeDir) != 1 {
		t.Fatal("segment file count = 1 wanted, got different count")
	}
	segmentName := firstSegmentFileForTest(t, storeDir)
	segmentBytes, err := os.ReadFile(filepath.Join(storeDir, "segments", segmentName))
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
	if trailer.Type != "seal" || trailer.Cells != 3 || trailer.MerkleRoot == "" || trailer.PrevSeal != "" {
		t.Fatalf("unexpected trailer: %+v", trailer)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(storeDir, "MANIFEST-000001.jsonl"))
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	if !bytes.Contains(manifestBytes, []byte(trailer.MerkleRoot)) {
		t.Fatal("MANIFEST does not contain the segment root")
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("second SealActiveSegment: %v", err)
	}
	if countSegmentFilesForTest(t, storeDir) != 1 {
		t.Fatal("segment file count after empty seal changed from 1")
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
	segmentName := firstSegmentFileForTest(t, storeDir)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	segmentPath := filepath.Join(storeDir, "segments", segmentName)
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
