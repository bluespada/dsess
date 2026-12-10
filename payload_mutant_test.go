package dsess

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type payloadDetailPayload struct {
	Label string `json:"label"`
}

type payloadNotePayload struct {
	Title   string               `json:"title"`
	Count   int                  `json:"count"`
	Comment *string              `json:"comment"`
	Detail  payloadDetailPayload `json:"detail"`
}

func buildPayloadNoteContractsForTest() []Contract {
	return []Contract{{Name: "payload.note", Version: 1, Prototype: payloadNotePayload{}}}
}

func openPayloadContractMemoryDBForTest(t *testing.T) *DB {
	t.Helper()
	db, err := OpenMemory(&Options{Contracts: buildPayloadNoteContractsForTest()})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	return db
}

func TestShouldAppendAndReadBackPayloadWhenObjectConforms_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	ref, err := db.Append("payload.note", json.RawMessage(`{"title":"alpha","count":3,"detail":{"label":"one"}}`))
	if err != nil {
		t.Fatalf("Append conforming payload: %v", err)
	}
	storedCell := db.byID[string(ref)]
	if storedCell == nil {
		t.Fatalf("stored cell %s missing", ref)
	}
	if string(storedCell.Payload) != `{"title":"alpha","count":3,"detail":{"label":"one"}}` {
		t.Fatalf("stored payload = %s, want handwritten literal", storedCell.Payload)
	}
	if db.leaf != string(ref) || len(db.order) != 2 {
		t.Fatalf("leaf/order = %q/%d, want appended ref and 2", db.leaf, len(db.order))
	}
}

func TestShouldRejectPayloadWhenRequiredFieldIsMissing_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("payload.note", json.RawMessage(`{"title":"alpha","detail":{"label":"one"}}`))
	if err == nil {
		t.Fatal("Append missing required count succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"count"`) {
		t.Fatalf("error = %v, want it to name missing count", err)
	}
	if ref != "" {
		t.Fatalf("Append ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectPayloadWhenNonNullableFieldIsNull_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("payload.note", json.RawMessage(`{"title":null,"count":3,"detail":{"label":"one"}}`))
	if err == nil {
		t.Fatal("Append null title succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"title"`) {
		t.Fatalf("error = %v, want it to name null title", err)
	}
	if ref != "" {
		t.Fatalf("Append ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldAcceptPayloadWhenNullableFieldIsNull_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	ref, err := db.Append("payload.note", json.RawMessage(`{"title":"alpha","count":3,"comment":null,"detail":{"label":"one"}}`))
	if err != nil {
		t.Fatalf("Append null comment: %v", err)
	}
	storedCell := db.byID[string(ref)]
	if storedCell == nil {
		t.Fatalf("stored cell %s missing", ref)
	}
	if string(storedCell.Payload) != `{"title":"alpha","count":3,"comment":null,"detail":{"label":"one"}}` {
		t.Fatalf("stored payload = %s, want handwritten literal", storedCell.Payload)
	}
	if db.leaf != string(ref) || len(db.order) != 2 {
		t.Fatalf("leaf/order = %q/%d, want appended ref and 2", db.leaf, len(db.order))
	}
}

func TestShouldRejectPayloadWhenUnknownTopLevelKeyIsPresent_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("payload.note", json.RawMessage(`{"title":"alpha","count":3,"detail":{"label":"one"},"bogus":1}`))
	if err == nil {
		t.Fatal("Append unknown bogus key succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"bogus"`) {
		t.Fatalf("error = %v, want it to name bogus", err)
	}
	if ref != "" {
		t.Fatalf("Append ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectPayloadWhenFieldTypeIsWrong_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("payload.note", json.RawMessage(`{"title":"alpha","count":"three","detail":{"label":"one"}}`))
	if err == nil {
		t.Fatal("Append string count succeeded, want error")
	}
	if !strings.Contains(err.Error(), "count") {
		t.Fatalf("error = %v, want it to name count", err)
	}
	if ref != "" {
		t.Fatalf("Append ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectPayloadWhenNestedStructHasUnknownField_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("payload.note", json.RawMessage(`{"title":"alpha","count":3,"detail":{"label":"one","extra":1}}`))
	if err == nil {
		t.Fatal("Append nested extra field succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"extra"`) {
		t.Fatalf("error = %v, want it to name extra", err)
	}
	if ref != "" {
		t.Fatalf("Append ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectPayloadWhenPayloadIsNotAnObject_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("payload.note", json.RawMessage(`"hello"`))
	if err == nil {
		t.Fatal("Append string payload succeeded, want error")
	}
	if !strings.Contains(err.Error(), "JSON object") {
		t.Fatalf("error = %v, want it to name JSON object", err)
	}
	if ref != "" {
		t.Fatalf("Append ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldIndexNothingWhenBatchHasOneNonconformingCell_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	refs, err := db.AppendBatch([]CellInput{
		{Kind: "payload.note", Payload: json.RawMessage(`{"title":"alpha","count":3,"detail":{"label":"one"}}`)},
		{Kind: "payload.note", Payload: json.RawMessage(`{"title":"beta","detail":{"label":"two"}}`)},
	})
	if err == nil {
		t.Fatal("AppendBatch with missing count succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"count"`) {
		t.Fatalf("error = %v, want it to name missing count", err)
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch refs = %v, want none", refs)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore || len(db.byID) != 1 {
		t.Fatalf("state changed leaf=%q order=%d byID=%d, want %q/%d/1", db.leaf, len(db.order), len(db.byID), leafBefore, orderBefore)
	}
}

func TestShouldReportConformanceBeforeDepWhenBothFail_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	refs, err := db.AppendBatch([]CellInput{{
		Kind:    "payload.note",
		Payload: json.RawMessage(`{"title":"alpha","detail":{"label":"one"}}`),
		Deps:    []Ref{Ref("ffffffffffffffffffffffffffffffff")},
	}})
	if err == nil {
		t.Fatal("AppendBatch missing count with bad dep succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"count"`) {
		t.Fatalf("error = %v, want conformance error naming count", err)
	}
	if strings.Contains(err.Error(), "does not resolve") {
		t.Fatalf("error = %v, want conformance to beat dep error", err)
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch refs = %v, want none", refs)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldAcceptNullValueWhenSettingKey_FR006(t *testing.T) {
	db := openPayloadContractMemoryDBForTest(t)
	defer db.Close()
	if _, err := db.Set("nullable", json.RawMessage(`null`)); err != nil {
		t.Fatalf("Set null value: %v", err)
	}
	value, ok, err := db.Get("nullable", GetOptions{})
	if err != nil || !ok {
		t.Fatalf("Get nullable = %s, %v, %v, want present", value, ok, err)
	}
	if string(value) != `null` {
		t.Fatalf("value = %s, want null literal", value)
	}
}

func TestShouldFailOpenWhenCommittedActiveCellViolatesContract_FR006(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell := buildGenesisForLoadTest(t)
	violatingCell := buildStagedCellForTest(t, Ref(genesisCell.ID), 1, `{"key":"alpha"}`)
	activeContent := joinLinesForTest(t, genesisCell, violatingCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	_, err := Open(storeDir, nil)
	if err == nil {
		t.Fatal("Open with committed violating cell succeeded, want error")
	}
	if !strings.Contains(err.Error(), violatingCell.ID) {
		t.Fatalf("error = %v, want it to name cell %s", err, violatingCell.ID)
	}
	if !strings.Contains(err.Error(), `"value"`) {
		t.Fatalf("error = %v, want it to name missing value", err)
	}
}

func TestShouldFailOpenWhenCommittedCellKindHasNoContract_FR006(t *testing.T) {
	storeDir := buildHandmadeStoreForLoadTest(t)
	genesisCell := buildGenesisForLoadTest(t)
	ghostCell := buildStagedCellForTest(t, Ref(genesisCell.ID), 1, `{"key":"alpha","value":1}`)
	ghostCell.Kind = "ghost.kind"
	ghostCell.ContentHash = ComputeCellHash(ghostCell)
	activeContent := joinLinesForTest(t, genesisCell, ghostCell)
	if err := os.WriteFile(buildFreshActiveSegmentPathForTest(t, storeDir), activeContent, 0o600); err != nil {
		t.Fatalf("write active segment: %v", err)
	}
	_, err := Open(storeDir, nil)
	if err == nil {
		t.Fatal("Open with ghost kind cell succeeded, want error")
	}
	if !strings.Contains(err.Error(), ghostCell.ID) {
		t.Fatalf("error = %v, want it to name cell %s", err, ghostCell.ID)
	}
	if !strings.Contains(err.Error(), `"ghost.kind"`) {
		t.Fatalf("error = %v, want it to name ghost.kind", err)
	}
}

func TestShouldFailOpenWhenSealedCellViolatesContract_FR006(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	genesisID := db.leaf
	violatingCell := buildStagedCellForTest(t, Ref(genesisID), 1, `{"key":"alpha"}`)
	writtenBytes, err := commitCandidateCells(db, []*Cell{violatingCell})
	if err != nil {
		t.Fatalf("commit violating cell: %v", err)
	}
	db.activeBytes += writtenBytes
	indexCellAndAdvanceLeaf(db, violatingCell)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err = Open(storeDir, nil)
	if err == nil {
		t.Fatal("Open with sealed violating cell succeeded, want error")
	}
	if !strings.Contains(err.Error(), violatingCell.ID) {
		t.Fatalf("error = %v, want it to name cell %s", err, violatingCell.ID)
	}
	if !strings.Contains(err.Error(), `"value"`) {
		t.Fatalf("error = %v, want it to name missing value", err)
	}
}

func TestShouldReopenStoreWhenCommittedPayloadConforms_FR006(t *testing.T) {
	storeDir := t.TempDir()
	contracts := buildPayloadNoteContractsForTest()
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: contracts})
	ref, err := db.Append("payload.note", json.RawMessage(`{"title":"alpha","count":3,"detail":{"label":"one"}}`))
	if err != nil {
		t.Fatalf("Append conforming payload: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{Contracts: contracts})
	defer reopenedDB.Close()
	storedCell := reopenedDB.byID[string(ref)]
	if storedCell == nil {
		t.Fatalf("stored cell %s missing after reopen", ref)
	}
	if string(storedCell.Payload) != `{"title":"alpha","count":3,"detail":{"label":"one"}}` {
		t.Fatalf("payload after reopen = %s, want handwritten literal", storedCell.Payload)
	}
	if reopenedDB.leaf != string(ref) || len(reopenedDB.order) != 2 {
		t.Fatalf("leaf/order after reopen = %q/%d, want ref and 2", reopenedDB.leaf, len(reopenedDB.order))
	}
}
