package dsess

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDurableRewindThenAppendSurvivesReopen_FR020_FR021_FR026(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	alphaRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close first: %v", err)
	}
	db = openDurableDBForTest(t, storeDir, nil)
	if _, err := db.Set("beta", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close second: %v", err)
	}
	db = openDurableDBForTest(t, storeDir, nil)
	if err := db.Rewind(alphaRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if _, err := db.Set("gamma", json.RawMessage(`"three"`)); err != nil {
		t.Fatalf("Set gamma: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close third: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	alphaValue, alphaOK, err := reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !alphaOK || string(alphaValue) != `"one"` {
		t.Fatalf("Get alpha after reopen = %s, %v, %v", alphaValue, alphaOK, err)
	}
	gammaValue, gammaOK, err := reopenedDB.Get("gamma", GetOptions{})
	if err != nil || !gammaOK || string(gammaValue) != `"three"` {
		t.Fatalf("Get gamma after reopen = %s, %v, %v", gammaValue, gammaOK, err)
	}
	if _, betaOK, err := reopenedDB.Get("beta", GetOptions{}); err != nil || betaOK {
		t.Fatalf("Get beta on new branch = %v, %v, want absent", betaOK, err)
	}
}

func TestLoadDiscardsTornManifestTail_FR026_FR027(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	alphaRef := appendKVSetCell(t, db, `{"key":"alpha","value":"one"}`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	manifestPath := filepath.Join(storeDir, "MANIFEST-000001.jsonl")
	appendRawBytesForTest(t, manifestPath, []byte(`{"type":"seal","segm`))
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if _, exists := reopenedDB.byID[string(alphaRef)]; !exists {
		t.Fatalf("cell %s missing after torn MANIFEST recovery", alphaRef)
	}
	if _, err := reopenedDB.Set("beta", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set beta after torn MANIFEST recovery: %v", err)
	}
	if err := reopenedDB.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment after torn MANIFEST recovery: %v", err)
	}
}

func TestLoadRejectsEditedActivePayload_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"alpha","value":"one"}`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	activeBytes, err := os.ReadFile(activePath)
	if err != nil {
		t.Fatalf("read active segment: %v", err)
	}
	flipAt := bytes.Index(activeBytes, []byte("alpha"))
	if flipAt < 0 {
		t.Fatal("payload marker not found in active segment")
	}
	activeBytes[flipAt+4] = 'X'
	if err := os.WriteFile(activePath, activeBytes, 0o600); err != nil {
		t.Fatalf("rewrite active segment: %v", err)
	}
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with edited active payload succeeded, want error")
	}
}

func TestLoadRejectsEditedActiveTimestamp_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	appendKVSetCell(t, db, `{"key":"alpha","value":"one"}`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	activeBytes, err := os.ReadFile(activePath)
	if err != nil {
		t.Fatalf("read active segment: %v", err)
	}
	markerAt := bytes.Index(activeBytes, []byte(`"timestamp":"`))
	if markerAt < 0 {
		t.Fatal("timestamp marker not found in active segment")
	}
	yearDigitAt := markerAt + len(`"timestamp":"`) + 2
	activeBytes[yearDigitAt] = '9'
	if err := os.WriteFile(activePath, activeBytes, 0o600); err != nil {
		t.Fatalf("rewrite active segment: %v", err)
	}
	if _, err := Open(storeDir, nil); err == nil {
		t.Fatal("open with edited active timestamp succeeded, want error")
	}
}

func TestAppendRejectsDuplicateDeps_FR013(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
		Key   string `json:"key"`
		Value int    `json:"value"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	targetRef := appendKVSetCell(t, db, `{"key":"target","value":1}`)
	duplicateInput := CellInput{Kind: "note", Payload: json.RawMessage(`{"key":"x","value":2}`), Deps: []Ref{targetRef, targetRef}}
	if _, err := db.AppendBatch([]CellInput{duplicateInput}); err == nil {
		t.Fatal("append with duplicate deps succeeded, want error")
	}
}
