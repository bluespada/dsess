package dsess

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func assertVersion7SegmentNameForTest(t *testing.T, segmentName string) {
	t.Helper()
	if !strings.HasSuffix(segmentName, ".jsonl") {
		t.Fatalf("segment name %q does not end in .jsonl", segmentName)
	}
	parsedUUID, err := uuid.Parse(strings.TrimSuffix(segmentName, ".jsonl"))
	if err != nil {
		t.Fatalf("segment name %q is not a UUID: %v", segmentName, err)
	}
	if parsedUUID.Version() != 7 {
		t.Fatalf("segment name %q UUID version = %d, want 7", segmentName, parsedUUID.Version())
	}
	if parsedUUID.String()+".jsonl" != segmentName {
		t.Fatalf("segment name %q does not round-trip as UUID %q plus .jsonl", segmentName, parsedUUID.String())
	}
}

func renameSealedSegmentForTest(t *testing.T, storeDir string, previousName string, newName string) {
	t.Helper()
	previousPath := filepath.Join(storeDir, "segments", previousName)
	segmentBytes, err := os.ReadFile(previousPath)
	if err != nil {
		t.Fatalf("read sealed segment %s: %v", previousName, err)
	}
	previousSegmentField := []byte(`"segment":"` + previousName + `"`)
	renamedBytes := bytes.Replace(segmentBytes, previousSegmentField, []byte(`"segment":"`+newName+`"`), 1)
	if bytes.Equal(renamedBytes, segmentBytes) {
		t.Fatalf("segment field for %s not found in sealed segment", previousName)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "segments", newName), renamedBytes, 0o600); err != nil {
		t.Fatalf("write renamed sealed segment %s: %v", newName, err)
	}
	if err := os.Remove(previousPath); err != nil {
		t.Fatalf("remove sealed segment %s: %v", previousName, err)
	}
	rewriteManifestSegmentNameForTest(t, storeDir, previousName, newName)
}

func rewriteManifestSegmentNameForTest(t *testing.T, storeDir string, previousName string, newName string) {
	t.Helper()
	manifestPath := filepath.Join(storeDir, "MANIFEST-000001.jsonl")
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	previousSegmentField := []byte(`"segment":"` + previousName + `"`)
	renamedBytes := bytes.Replace(manifestBytes, previousSegmentField, []byte(`"segment":"`+newName+`"`), 1)
	if bytes.Equal(renamedBytes, manifestBytes) {
		t.Fatalf("segment field for %s not found in MANIFEST", previousName)
	}
	if err := os.WriteFile(manifestPath, renamedBytes, 0o600); err != nil {
		t.Fatalf("write MANIFEST: %v", err)
	}
}

func TestShouldMintVersion7SegmentNameWhenCreatingLevelSegmentName_FR009(t *testing.T) {
	segmentName, err := newLevelSegmentName()
	if err != nil {
		t.Fatalf("newLevelSegmentName: %v", err)
	}
	assertVersion7SegmentNameForTest(t, segmentName)
	secondSegmentName, err := newLevelSegmentName()
	if err != nil {
		t.Fatalf("second newLevelSegmentName: %v", err)
	}
	assertVersion7SegmentNameForTest(t, secondSegmentName)
	if secondSegmentName == segmentName {
		t.Fatalf("second segment name %q equals first %q, want different names", secondSegmentName, segmentName)
	}
}

func TestShouldNameActiveSegmentWithVersion7UUIDWhenOpeningFreshStore_FR009(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	assertVersion7SegmentNameForTest(t, db.activeSegment)
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	if filepath.Base(activePath) != db.activeSegment {
		t.Fatalf("active file basename = %q, want db active segment %q", filepath.Base(activePath), db.activeSegment)
	}
}

func TestShouldKeepActiveBasenameWhenSealingSegment_FR009(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	activeBeforeSeal := db.activeSegment
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	segmentBytes, err := os.ReadFile(filepath.Join(storeDir, "segments", activeBeforeSeal))
	if err != nil {
		t.Fatalf("read sealed segment under active basename %s: %v", activeBeforeSeal, err)
	}
	lines := splitNonEmptyLines(segmentBytes)
	var trailer segmentTrailer
	if err := json.Unmarshal(lines[len(lines)-1], &trailer); err != nil {
		t.Fatalf("parse trailer: %v", err)
	}
	if trailer.Segment != activeBeforeSeal {
		t.Fatalf("trailer segment = %q, want active basename %q", trailer.Segment, activeBeforeSeal)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(storeDir, "MANIFEST-000001.jsonl"))
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	if strings.Count(string(manifestBytes), activeBeforeSeal) != 1 {
		t.Fatalf("MANIFEST mentions segment %s %d times, want exactly 1", activeBeforeSeal, strings.Count(string(manifestBytes), activeBeforeSeal))
	}
}

func TestShouldMintDifferentActiveSegmentWhenSealReplacesActiveFile_FR009(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	activeBeforeSeal := db.activeSegment
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if db.activeSegment == activeBeforeSeal {
		t.Fatalf("active segment after seal = %q, want a new name different from sealed %q", db.activeSegment, activeBeforeSeal)
	}
	assertVersion7SegmentNameForTest(t, db.activeSegment)
	assertVersion7SegmentNameForTest(t, activeBeforeSeal)
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	if filepath.Base(activePath) != db.activeSegment {
		t.Fatalf("active file basename = %q, want new active segment %q", filepath.Base(activePath), db.activeSegment)
	}
	if _, err := os.Stat(filepath.Join(storeDir, "active", activeBeforeSeal)); !os.IsNotExist(err) {
		t.Fatalf("sealed active file %s still exists in active directory, stat err = %v", activeBeforeSeal, err)
	}
}

func TestShouldRecreateMissingActiveSegmentWhenReopeningSealedStore_FR009(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	missingSegmentName := db.activeSegment
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := os.Remove(findSingleActiveSegmentPathForTest(t, storeDir)); err != nil {
		t.Fatalf("remove active segment: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if reopenedDB.activeSegment == missingSegmentName {
		t.Fatalf("recreated active segment = %q, want a fresh name different from missing %q", reopenedDB.activeSegment, missingSegmentName)
	}
	assertVersion7SegmentNameForTest(t, reopenedDB.activeSegment)
	afterRef, err := reopenedDB.Set("beta", json.RawMessage(`"two"`))
	if err != nil {
		t.Fatalf("Set beta after reopen: %v", err)
	}
	appendedCell := reopenedDB.byID[string(afterRef)]
	if appendedCell == nil {
		t.Fatalf("appended cell %s missing after reopen", afterRef)
	}
	if reopenedDB.posByID[appendedCell.ID] != 2 {
		t.Fatalf("appended cell position = %d, want 2 after sealed genesis and alpha", reopenedDB.posByID[appendedCell.ID])
	}
	value, ok, err := reopenedDB.Get("beta", GetOptions{})
	if err != nil || !ok || string(value) != `"two"` {
		t.Fatalf("Get beta after reopen = %s, %v, %v, want \"two\"", value, ok, err)
	}
	value, ok, err = reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha after reopen = %s, %v, %v, want \"one\"", value, ok, err)
	}
}

func TestShouldRejectOpenWhenMultipleActiveSegmentFilesExist_FR009(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	extraPath := filepath.Join(storeDir, "active", "00000000-0000-7000-8000-000000000001.jsonl")
	if err := os.WriteFile(extraPath, nil, 0o600); err != nil {
		t.Fatalf("write extra active segment: %v", err)
	}
	reopenedDB, err := Open(storeDir, nil)
	if reopenedDB != nil {
		reopenedDB.Close()
		t.Fatalf("reopened DB = %+v, want nil when multiple active segment files exist", reopenedDB)
	}
	if err == nil {
		t.Fatal("open with multiple active segment files succeeded, want error")
	}
	if !strings.Contains(err.Error(), "multiple active segment files") {
		t.Fatalf("open with multiple active segment files error = %q, want multiple active segment files detail", err.Error())
	}
}

func TestShouldLoadSealedSegmentsInManifestOrderWhenFilenamesSortDifferently_FR009(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	firstSegmentName := db.activeSegment
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("first SealActiveSegment: %v", err)
	}
	secondSegmentName := db.activeSegment
	if _, err := db.Set("beta", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("second SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	renameSealedSegmentForTest(t, storeDir, firstSegmentName, "ffffffff-ffff-7fff-bfff-ffffffffffff.jsonl")
	renameSealedSegmentForTest(t, storeDir, secondSegmentName, "00000000-0000-7000-8000-000000000000.jsonl")
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha after manifest-order reopen = %s, %v, %v, want \"one\"", value, ok, err)
	}
	value, ok, err = reopenedDB.Get("beta", GetOptions{})
	if err != nil || !ok || string(value) != `"two"` {
		t.Fatalf("Get beta after manifest-order reopen = %s, %v, %v, want \"two\"", value, ok, err)
	}
	gammaRef, err := reopenedDB.Set("gamma", json.RawMessage(`"three"`))
	if err != nil {
		t.Fatalf("Set gamma after manifest-order reopen: %v", err)
	}
	appendedCell := reopenedDB.byID[string(gammaRef)]
	if appendedCell == nil {
		t.Fatalf("appended cell %s missing after manifest-order reopen", gammaRef)
	}
	if reopenedDB.posByID[appendedCell.ID] != 3 {
		t.Fatalf("appended cell position = %d, want 3 after genesis, alpha, and beta", reopenedDB.posByID[appendedCell.ID])
	}
}
