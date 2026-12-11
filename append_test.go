package dsess

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func openDurableDBForTest(t *testing.T, storeDir string, opts *Options) *DB {
	t.Helper()
	db, err := Open(storeDir, opts)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func skipReadonlyDirectorySealTestOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("read-only directory attribute does not block file creation on windows")
	}
}

func appendKVSetCell(t *testing.T, db *DB, payload string) Ref {
	t.Helper()
	ref, err := db.appendOneInternal(kvSetKind, json.RawMessage(payload))
	if err != nil {
		t.Fatalf("append kv.set cell: %v", err)
	}
	return ref
}

func TestAppendBatchReopenDurableCells_FR001_FR026(t *testing.T) {
	storeDir := t.TempDir()
	batchContracts := []Contract{{Name: "note", Version: 1, Prototype: struct {
		K string `json:"k"`
		V int    `json:"v"`
	}{}}}
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: batchContracts})
	firstRef := appendKVSetCell(t, db, `{"key":"a","value":1}`)
	batchRefs, err := db.AppendBatch([]CellInput{
		{Kind: "note", Payload: json.RawMessage(`{"k":"b","v":2}`)},
		{Kind: "note", Payload: json.RawMessage(`{"k":"c","v":3}`)},
	})
	if err != nil {
		t.Fatalf("AppendBatch: %v", err)
	}
	wantPayloads := map[string]string{
		string(firstRef):     `{"key":"a","value":1}`,
		string(batchRefs[0]): `{"k":"b","v":2}`,
		string(batchRefs[1]): `{"k":"c","v":3}`,
	}
	leafBeforeClose := db.leaf
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{Contracts: batchContracts})
	defer reopenedDB.Close()
	if reopenedDB.leaf != leafBeforeClose {
		t.Fatalf("leaf after reopen = %q, want %q", reopenedDB.leaf, leafBeforeClose)
	}
	if len(reopenedDB.order) != 4 {
		t.Fatalf("cell count after reopen = %d, want 4", len(reopenedDB.order))
	}
	for refID, wantPayload := range wantPayloads {
		cell, exists := reopenedDB.byID[refID]
		if !exists {
			t.Fatalf("cell %s missing after reopen", refID)
		}
		if string(cell.Payload) != wantPayload {
			t.Fatalf("cell %s payload = %s, want %s", refID, cell.Payload, wantPayload)
		}
	}
}

func TestAutoSealAtTinyCellLimit_FR003(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{SealCells: 3})
	defer db.Close()
	appendKVSetCell(t, db, `{"key":"a","value":1}`)
	appendKVSetCell(t, db, `{"key":"b","value":2}`)
	appendKVSetCell(t, db, `{"key":"c","value":3}`)
	if countSegmentFilesForTest(t, storeDir) != 1 {
		t.Fatal("sealed segment file count is not 1")
	}
	segmentBytes, err := os.ReadFile(filepath.Join(storeDir, "segments", firstSegmentFileForTest(t, storeDir)))
	if err != nil {
		t.Fatalf("read sealed segment: %v", err)
	}
	if len(splitNonEmptyLines(segmentBytes)) != 4 {
		t.Fatalf("sealed segment lines = %d, want 4 including trailer", len(splitNonEmptyLines(segmentBytes)))
	}
}

func TestConsumeSettledAfterReopen_FR014(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	targetRef, err := db.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	if _, err := db.Consume(targetRef); err != nil {
		t.Fatalf("Consume target: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if _, err := reopenedDB.Consume(targetRef); err == nil {
		t.Fatal("second consume after reopen succeeded, want error")
	}
}

func TestAppendRejectsMultilineOrInvalidPayload_FR008(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
		K string `json:"k"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Append("note", json.RawMessage("{\"k\":\n\"a\"}")); err == nil {
		t.Fatal("append with newline payload succeeded, want error")
	}
	if _, err := db.Append("note", json.RawMessage("{not json")); err == nil {
		t.Fatal("append with invalid JSON payload succeeded, want error")
	}
	if _, err := db.Append("note", nil); err == nil {
		t.Fatal("append with nil payload succeeded, want error")
	}
}

func TestAppendAcknowledgesOnlyAfterDurableWrite_FR016(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	ref := appendKVSetCell(t, db, `{"key":"durable","value":1}`)
	activeBytes, err := os.ReadFile(findSingleActiveSegmentPathForTest(t, storeDir))
	if err != nil {
		t.Fatalf("read active segment: %v", err)
	}
	if !bytes.Contains(activeBytes, []byte(string(ref))) {
		t.Fatal("acknowledged cell absent from active segment after Append returned")
	}
	if !bytes.Contains(activeBytes, []byte(`"type":"commit"`)) {
		t.Fatal("commit marker absent from active segment after Append returned")
	}
}

func TestOpenEmptyDirString_FR001(t *testing.T) {
	if _, err := Open("", nil); err == nil {
		t.Fatal("Open with empty dir succeeded, want error")
	}
}

func TestLoadDiscardsTornTail_FR027(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	ref := appendKVSetCell(t, db, `{"key":"a","value":1}`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	appendRawBytesForTest(t, activePath, []byte(`{"id":"torn`))
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if _, exists := reopenedDB.byID[string(ref)]; !exists {
		t.Fatalf("acknowledged cell %s missing after torn tail recovery", ref)
	}
	if reopenedDB.leaf != string(ref) {
		t.Fatalf("leaf = %q, want %q", reopenedDB.leaf, ref)
	}
}

func TestLoadDropsUnmarkedBatchTail_FR027(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	leafRef := appendKVSetCell(t, db, `{"key":"a","value":1}`)
	unmarkedCell := buildStagedCellForTest(t, db.byID[string(leafRef)], `{"key":"b","value":2}`)
	unmarkedLine, err := marshalCellLineBytes(unmarkedCell)
	if err != nil {
		t.Fatalf("marshal unmarked cell: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	appendRawBytesForTest(t, findSingleActiveSegmentPathForTest(t, storeDir), unmarkedLine)
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if _, exists := reopenedDB.byID[unmarkedCell.ID]; exists {
		t.Fatal("unmarked cell became visible after reopen")
	}
	if reopenedDB.leaf != string(leafRef) {
		t.Fatalf("leaf = %q, want %q", reopenedDB.leaf, leafRef)
	}
}

func buildStagedCellForTest(t *testing.T, parent *Cell, payload string) *Cell {
	t.Helper()
	cellID, err := generateCellID()
	if err != nil {
		t.Fatalf("mint cell id: %v", err)
	}
	cell := &Cell{
		ID:        cellID,
		ParentID:  parent.ID,
		PrevHash:  parent.Seq,
		Timestamp: time.Now().UTC(),
		Kind:      kvSetKind,
		Payload:   json.RawMessage(payload),
	}
	reassignStagedCellHashForTest(cell)
	return cell
}

func reassignStagedCellHashForTest(cell *Cell) {
	cell.ContentHash = ComputeCellHash(cell)
	cell.Seq = cell.ContentHash
}

func splitNonEmptyLines(rawBytes []byte) [][]byte {
	var lines [][]byte
	for _, line := range splitRawLines(rawBytes) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		lines = append(lines, trimmed)
	}
	return lines
}

func TestShouldRejectSharedDepAcrossBatchCells_FR013(t *testing.T) {
	db, err := OpenMemory(&Options{Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
		Key   string `json:"key"`
		Value int    `json:"value"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	targetRef, err := db.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	_, err = db.AppendBatch([]CellInput{
		{Kind: "note", Payload: json.RawMessage(`{"key":"x","value":2}`), Deps: []Ref{targetRef}},
		{Kind: "note", Payload: json.RawMessage(`{"key":"y","value":3}`), Deps: []Ref{targetRef}},
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("AppendBatch shared dep error = %v, want ErrInvalidInput", err)
	}
}

func openPayloadLimitDBForTest(t *testing.T, limit int64) *DB {
	t.Helper()
	db, err := OpenMemory(&Options{
		MaxPayloadBytes: limit,
		Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
			K string `json:"k"`
		}{}}},
	})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestShouldAcceptPayloadAtLimitAndRejectAboveLimit_FR008_FR009_FR010_FR013(t *testing.T) {
	db := openPayloadLimitDBForTest(t, 14)
	ref, err := db.Append("note", json.RawMessage(`{"k":"abcdef"}`))
	if err != nil {
		t.Fatalf("Append payload at limit: %v", err)
	}
	leafBefore := db.leaf
	orderBefore := len(db.order)
	if _, err := db.Append("note", json.RawMessage(`{"k":"abcdefg"}`)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Append payload above limit error = %v, want ErrInvalidInput", err)
	}
	if db.leaf != leafBefore {
		t.Fatalf("leaf after oversized append = %q, want %q", db.leaf, leafBefore)
	}
	if len(db.order) != orderBefore {
		t.Fatalf("cell count after oversized append = %d, want %d", len(db.order), orderBefore)
	}
	if string(ref) != db.leaf {
		t.Fatalf("accepted ref = %q, want leaf %q", ref, db.leaf)
	}
}

func TestShouldRejectWholeBatchWhenOnePayloadExceedsLimit_FR011(t *testing.T) {
	db := openPayloadLimitDBForTest(t, 14)
	orderBefore := len(db.order)
	_, err := db.AppendBatch([]CellInput{
		{Kind: "note", Payload: json.RawMessage(`{"k":"abcde"}`)},
		{Kind: "note", Payload: json.RawMessage(`{"k":"abcdefg"}`)},
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("AppendBatch oversized error = %v, want ErrInvalidInput", err)
	}
	if len(db.order) != orderBefore {
		t.Fatalf("cell count after rejected batch = %d, want %d", len(db.order), orderBefore)
	}
}

func TestShouldNotCountDepsTowardPayloadLimit_FR014(t *testing.T) {
	db := openPayloadLimitDBForTest(t, 14)
	targetRef, err := db.Append("note", json.RawMessage(`{"k":"abcdef"}`))
	if err != nil {
		t.Fatalf("Append target: %v", err)
	}
	if _, err := db.AppendBatch([]CellInput{
		{Kind: "note", Payload: json.RawMessage(`{"k":"abcdef"}`), Deps: []Ref{targetRef}},
	}); err != nil {
		t.Fatalf("Append payload at limit with dep: %v", err)
	}
}

func TestShouldRejectOversizedSetValue_FR012(t *testing.T) {
	db := openPayloadLimitDBForTest(t, 64)
	if _, err := db.Set("k", json.RawMessage(`"small"`)); err != nil {
		t.Fatalf("Set small: %v", err)
	}
	oversizedValue := json.RawMessage(`"` + strings.Repeat("a", 100) + `"`)
	if _, err := db.Set("k", oversizedValue); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Set oversized error = %v, want ErrInvalidInput", err)
	}
	value, ok, err := db.Get("k", GetOptions{})
	if err != nil || !ok || string(value) != `"small"` {
		t.Fatalf("Get after rejected Set = %s, %v, %v, want small", value, ok, err)
	}
}
