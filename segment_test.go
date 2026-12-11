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
		if strings.HasSuffix(entry.Name(), ".jsonl") {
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
		if strings.HasSuffix(entry.Name(), ".jsonl") {
			return entry.Name()
		}
	}
	t.Fatal("no segment file found")
	return ""
}

func TestSealActiveSegmentWritesTrailerAndManifest_FR006_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"a","value":1}`)
	appendKVSetCell(t, db, `{"key":"b","value":2}`)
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
	if trailer.Type != "seal" || trailer.Cells != 3 || trailer.MerkleRoot == "" || trailer.PrevSeal != zeroSeqHash {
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

func TestOpenRejectsTrailerCellCountMismatch_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"a","value":1}`)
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
	editedBytes := bytes.Replace(segmentBytes, []byte(`"cells":2`), []byte(`"cells":9`), 1)
	if bytes.Equal(editedBytes, segmentBytes) {
		t.Fatal("trailer cells field not found in segment")
	}
	if err := os.WriteFile(segmentPath, editedBytes, 0o600); err != nil {
		t.Fatalf("rewrite segment: %v", err)
	}
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with mismatched trailer cell count succeeded, want error")
	}
}

func TestOpenRejectsTrailingLineAfterSealTrailer_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"a","value":1}`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	segmentName := firstSegmentFileForTest(t, storeDir)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	appendRawBytesForTest(t, filepath.Join(storeDir, "segments", segmentName), []byte("{}\n"))
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with trailing line after trailer succeeded, want error")
	}
}

func TestOpenSkipsDuplicateSealEdit_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("a", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set a: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	manifestPath := filepath.Join(storeDir, "MANIFEST-000001.jsonl")
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	manifestLines := splitNonEmptyLines(manifestBytes)
	sealLine := manifestLines[len(manifestLines)-1]
	appendRawBytesForTest(t, manifestPath, append(sealLine, '\n'))
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("a", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get a after duplicate seal edit = %s, %v, %v", value, ok, err)
	}
}

func TestSealThenAppendSurvivesReopen_FR006(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"before","value":1}`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	afterRef := appendKVSetCell(t, db, `{"key":"after","value":2}`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	cell, exists := reopenedDB.byID[string(afterRef)]
	if !exists {
		t.Fatalf("post-seal cell %s missing after reopen", afterRef)
	}
	if string(cell.Payload) != `{"key":"after","value":2}` {
		t.Fatalf("post-seal payload = %s", cell.Payload)
	}
}

func TestShouldRetrySealAfterRotationFailure_FR006_FR028(t *testing.T) {
	skipReadonlyDirectorySealTestOnWindows(t)
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	activeDir := filepath.Join(storeDir, "active")
	if err := os.Chmod(activeDir, 0o500); err != nil {
		t.Fatalf("chmod active dir: %v", err)
	}
	t.Cleanup(func() { os.Chmod(activeDir, 0o700) })
	if err := db.SealActiveSegment(); err == nil {
		t.Fatal("seal with read-only active dir succeeded, want error")
	}
	if _, err := db.Set("beta", json.RawMessage(`"two"`)); err == nil {
		t.Fatal("Set beta during seal failure succeeded, want error")
	}
	if err := os.Chmod(activeDir, 0o700); err != nil {
		t.Fatalf("restore active dir: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("retry seal: %v", err)
	}
	if _, err := db.Set("beta", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set beta after seal recovery: %v", err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(storeDir, "MANIFEST-000001.jsonl"))
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	segmentName := firstSegmentFileForTest(t, storeDir)
	if strings.Count(string(manifestBytes), segmentName) != 1 {
		t.Fatalf("MANIFEST mentions segment %s %d times, want exactly 1", segmentName, strings.Count(string(manifestBytes), segmentName))
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	alphaValue, alphaOK, alphaErr := reopenedDB.Get("alpha", GetOptions{})
	if alphaErr != nil || !alphaOK || string(alphaValue) != `"one"` {
		t.Fatalf("Get alpha after reopen = %s, %v, %v", alphaValue, alphaOK, alphaErr)
	}
	betaValue, betaOK, betaErr := reopenedDB.Get("beta", GetOptions{})
	if betaErr != nil || !betaOK || string(betaValue) != `"two"` {
		t.Fatalf("Get beta after reopen = %s, %v, %v", betaValue, betaOK, betaErr)
	}
}

func TestShouldRejectSealedTrailerCellCountMismatch_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"a","value":1}`)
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
	editedBytes := bytes.Replace(segmentBytes, []byte(`"cells":2`), []byte(`"cells":9`), 1)
	if bytes.Equal(editedBytes, segmentBytes) {
		t.Fatal("cells marker not found in segment trailer")
	}
	if err := os.WriteFile(segmentPath, editedBytes, 0o600); err != nil {
		t.Fatalf("rewrite segment: %v", err)
	}
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with wrong trailer cell count succeeded, want error")
	}
}

func TestShouldRejectTrailingLineAfterSealTrailer_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"a","value":1}`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	segmentName := firstSegmentFileForTest(t, storeDir)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	appendRawBytesForTest(t, filepath.Join(storeDir, "segments", segmentName), []byte("{}\n"))
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with trailing line after trailer succeeded, want error")
	}
}

func TestShouldSkipDuplicateManifestSealEdit_FR006(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	manifestPath := filepath.Join(storeDir, "MANIFEST-000001.jsonl")
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read MANIFEST: %v", err)
	}
	manifestLines := splitNonEmptyLines(manifestBytes)
	sealLine := manifestLines[len(manifestLines)-1]
	appendRawBytesForTest(t, manifestPath, append(sealLine, '\n'))
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha after duplicate edit reopen = %s, %v, %v", value, ok, err)
	}
}

func TestOpenDetectsTamperedSealedLine_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"a","value":1}`)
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
	flipAt := bytes.Index(segmentBytes, []byte(`"value":1`))
	if flipAt < 0 {
		t.Fatalf("payload marker not found in segment %s", segmentBytes)
	}
	segmentBytes[flipAt+8] = '9'
	if err := os.WriteFile(segmentPath, segmentBytes, 0o600); err != nil {
		t.Fatalf("rewrite segment: %v", err)
	}
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with tampered sealed line succeeded, want error")
	}
}

func TestShouldReopenAfterFailedSealRotationWithoutRetry_FR006_FR028(t *testing.T) {
	skipReadonlyDirectorySealTestOnWindows(t)
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("a", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set a: %v", err)
	}
	activeDir := filepath.Join(storeDir, "active")
	t.Cleanup(func() { os.Chmod(activeDir, 0o700) })
	if err := os.Chmod(activeDir, 0o500); err != nil {
		t.Fatalf("chmod active dir: %v", err)
	}
	if err := db.SealActiveSegment(); err == nil {
		t.Fatal("seal with unwritable active dir succeeded, want error")
	}
	if err := os.Chmod(activeDir, 0o700); err != nil {
		t.Fatalf("restore active dir: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	value, ok, err := reopenedDB.Get("a", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get a after reopen = %s, %v, %v", value, ok, err)
	}
	if _, err := reopenedDB.Set("b", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set b after reopen: %v", err)
	}
	if err := reopenedDB.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment after reopen: %v", err)
	}
	if err := reopenedDB.Close(); err != nil {
		t.Fatalf("Close reopened: %v", err)
	}
	secondReopenDB := openDurableDBForTest(t, storeDir, nil)
	defer secondReopenDB.Close()
	value, ok, err = secondReopenDB.Get("b", GetOptions{})
	if err != nil || !ok || string(value) != `"two"` {
		t.Fatalf("Get b after second reopen = %s, %v, %v", value, ok, err)
	}
}

func TestShouldChainSecondSealPrevSealToFirstRoot_FR011(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	if _, err := db.Set("a", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set a: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("first SealActiveSegment: %v", err)
	}
	if _, err := db.Set("b", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set b: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("second SealActiveSegment: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(storeDir, "segments"))
	if err != nil {
		t.Fatalf("read segments directory: %v", err)
	}
	var firstRoot string
	var secondPrevSeal string
	var secondRoot string
	segmentCount := 0
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".jsonl" {
			continue
		}
		segmentCount++
		segmentBytes, err := os.ReadFile(filepath.Join(storeDir, "segments", entry.Name()))
		if err != nil {
			t.Fatalf("read segment %s: %v", entry.Name(), err)
		}
		lines := splitNonEmptyLines(segmentBytes)
		var trailer segmentTrailer
		if err := json.Unmarshal(lines[len(lines)-1], &trailer); err != nil {
			t.Fatalf("parse trailer %s: %v", entry.Name(), err)
		}
		if trailer.PrevSeal == zeroSeqHash {
			firstRoot = trailer.MerkleRoot
		} else {
			secondPrevSeal = trailer.PrevSeal
			secondRoot = trailer.MerkleRoot
		}
	}
	if segmentCount != 2 {
		t.Fatalf("sealed segment count = %d, want 2", segmentCount)
	}
	if firstRoot == "" || secondRoot == "" || secondRoot == firstRoot {
		t.Fatalf("seal roots first=%q second=%q, want two distinct non-empty roots", firstRoot, secondRoot)
	}
	if secondPrevSeal != firstRoot {
		t.Fatalf("second trailer prevSeal = %q, want first root %q", secondPrevSeal, firstRoot)
	}
}
