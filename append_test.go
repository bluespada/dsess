package dsess

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func openDurableDBForTest(t *testing.T, storeDir string, opts *Options) *DB {
	t.Helper()
	db, err := Open(storeDir, opts)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return db
}

func appendKVSetCell(t *testing.T, db *DB, payload string) Ref {
	t.Helper()
	ref, err := db.Append(kvSetKind, json.RawMessage(payload))
	if err != nil {
		t.Fatalf("Append kv.set: %v", err)
	}
	return ref
}

func TestAppendBatchReopenDurableCells_FR001_FR026(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	firstRef := appendKVSetCell(t, db, `{"k":"a","v":1}`)
	batchRefs, err := db.AppendBatch([]CellInput{
		{Kind: kvSetKind, Payload: json.RawMessage(`{"k":"b","v":2}`)},
		{Kind: kvSetKind, Payload: json.RawMessage(`{"k":"c","v":3}`)},
	})
	if err != nil {
		t.Fatalf("AppendBatch: %v", err)
	}
	wantPayloads := map[string]string{
		string(firstRef):     `{"k":"a","v":1}`,
		string(batchRefs[0]): `{"k":"b","v":2}`,
		string(batchRefs[1]): `{"k":"c","v":3}`,
	}
	leafBeforeClose := db.leaf
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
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
	appendKVSetCell(t, db, `{"k":"a","v":1}`)
	appendKVSetCell(t, db, `{"k":"b","v":2}`)
	appendKVSetCell(t, db, `{"k":"c","v":3}`)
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
	targetRef := appendKVSetCell(t, db, `{"k":"a","v":1}`)
	if _, err := db.AppendBatch([]CellInput{{Kind: kvSetKind, Payload: json.RawMessage(`{"k":"b","v":2}`), Consumes: []Ref{targetRef}}}); err != nil {
		t.Fatalf("AppendBatch consuming target: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if _, err := reopenedDB.AppendBatch([]CellInput{{Kind: kvSetKind, Payload: json.RawMessage(`{"k":"c","v":3}`), Consumes: []Ref{targetRef}}}); err == nil {
		t.Fatal("second consume after reopen succeeded, want error")
	}
}

func TestAppendRejectsMultilineOrInvalidPayload_FR008(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Append(kvSetKind, json.RawMessage("{\"k\":\n\"a\"}")); err == nil {
		t.Fatal("append with newline payload succeeded, want error")
	}
	if _, err := db.Append(kvSetKind, json.RawMessage("{not json")); err == nil {
		t.Fatal("append with invalid JSON payload succeeded, want error")
	}
	if _, err := db.Append(kvSetKind, nil); err != nil {
		t.Fatalf("append with nil payload: %v", err)
	}
}

func TestAppendAcknowledgesOnlyAfterDurableWrite_FR016(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	ref := appendKVSetCell(t, db, `{"k":"durable","v":1}`)
	activeBytes, err := os.ReadFile(buildActiveSegmentPathForTest(storeDir, 0))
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
	ref := appendKVSetCell(t, db, `{"k":"a","v":1}`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	activePath := buildActiveSegmentPathForTest(storeDir, 0)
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
	leafRef := appendKVSetCell(t, db, `{"k":"a","v":1}`)
	unmarkedCell := buildStagedCellForTest(t, leafRef, db.nextSeq, `{"k":"b","v":2}`)
	unmarkedLine, err := marshalCellLineBytes(unmarkedCell)
	if err != nil {
		t.Fatalf("marshal unmarked cell: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	appendRawBytesForTest(t, buildActiveSegmentPathForTest(storeDir, 0), unmarkedLine)
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if _, exists := reopenedDB.byID[unmarkedCell.ID]; exists {
		t.Fatal("unmarked cell became visible after reopen")
	}
	if reopenedDB.leaf != string(leafRef) {
		t.Fatalf("leaf = %q, want %q", reopenedDB.leaf, leafRef)
	}
}

func buildStagedCellForTest(t *testing.T, parentRef Ref, seq int64, payload string) *Cell {
	t.Helper()
	cellID, err := generateCellID()
	if err != nil {
		t.Fatalf("mint cell id: %v", err)
	}
	cell := &Cell{
		ID:        cellID,
		ParentID:  string(parentRef),
		Seq:       seq,
		Timestamp: time.Now().UTC(),
		Kind:      kvSetKind,
		Payload:   json.RawMessage(payload),
	}
	cell.ContentHash = ComputeCellHash(cell)
	return cell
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
