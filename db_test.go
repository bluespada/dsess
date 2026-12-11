package dsess

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenCreatesGenesisCell_FR007(t *testing.T) {
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	if store.durable {
		t.Fatalf("OpenMemory durable = true, want false")
	}
	if len(store.order) != 1 {
		t.Fatalf("order length = %d, want 1", len(store.order))
	}
	genesisID := store.order[0]
	genesisCell := store.byID[genesisID]
	if genesisCell == nil {
		t.Fatalf("genesis cell %q missing from byID", genesisID)
	}
	if store.posByID[genesisCell.ID] != 0 {
		t.Fatalf("genesis position = %d, want 0", store.posByID[genesisCell.ID])
	}
	if genesisCell.Kind != genesisKind {
		t.Fatalf("genesis kind = %q, want %q", genesisCell.Kind, genesisKind)
	}
	if genesisCell.ParentID != "" {
		t.Fatalf("genesis parent = %q, want empty", genesisCell.ParentID)
	}
	if store.leaf != genesisID {
		t.Fatalf("leaf = %q, want genesis %q", store.leaf, genesisID)
	}
	if store.nextSeq != 1 {
		t.Fatalf("nextSeq = %d, want 1", store.nextSeq)
	}
	var payload struct {
		SealCells int   `json:"sealCells"`
		SealBytes int64 `json:"sealBytes"`
	}
	if err := json.Unmarshal(genesisCell.Payload, &payload); err != nil {
		t.Fatalf("unmarshal genesis payload: %v", err)
	}
	if payload.SealCells != 2049 {
		t.Fatalf("genesis sealCells = %d, want 2049", payload.SealCells)
	}
	if payload.SealBytes != 16777216 {
		t.Fatalf("genesis sealBytes = %d, want 16777216", payload.SealBytes)
	}
	if genesisCell.ContentHash != ComputeCellHash(genesisCell) {
		t.Fatalf("genesis content hash = %q, want recomputed %q", genesisCell.ContentHash, ComputeCellHash(genesisCell))
	}
}

func TestOpenRecordsDirectoryAndDurableFlag_FR002(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), "store")
	store, err := Open(storeDir, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	if !store.durable {
		t.Fatalf("Open durable = false, want true")
	}
	if store.dir != storeDir {
		t.Fatalf("Open dir = %q, want %q", store.dir, storeDir)
	}
	ref, err := store.Set("alpha", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set on Open store: %v", err)
	}
	if store.byID[string(ref)] == nil {
		t.Fatalf("appended cell %q missing from byID", string(ref))
	}
}

func TestOpenResolvesSealDefaults_FR003(t *testing.T) {
	cases := []struct {
		name string
		opts *Options
	}{
		{name: "nil options", opts: nil},
		{name: "empty options", opts: &Options{}},
		{name: "zero fields", opts: &Options{SealCells: 0, SealBytes: 0}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store, err := OpenMemory(testCase.opts)
			if err != nil {
				t.Fatalf("OpenMemory: %v", err)
			}
			defer store.Close()
			if store.sealCells != 2049 {
				t.Fatalf("sealCells = %d, want 2049", store.sealCells)
			}
			if store.sealBytes != 16777216 {
				t.Fatalf("sealBytes = %d, want 16777216", store.sealBytes)
			}
		})
	}
}

func TestOpenResolvesSealByteDefault_FR004(t *testing.T) {
	store, err := OpenMemory(&Options{SealCells: 11})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	if store.sealCells != 11 {
		t.Fatalf("sealCells = %d, want 11", store.sealCells)
	}
	if store.sealBytes != 16777216 {
		t.Fatalf("sealBytes = %d, want 16777216", store.sealBytes)
	}
}

func TestOpenHonorsSealOverrides_FR005(t *testing.T) {
	store, err := OpenMemory(&Options{SealCells: 3, SealBytes: 4096})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	if store.sealCells != 3 {
		t.Fatalf("sealCells = %d, want 3", store.sealCells)
	}
	if store.sealBytes != 4096 {
		t.Fatalf("sealBytes = %d, want 4096", store.sealBytes)
	}
	genesisCell := store.byID[store.leaf]
	var payload struct {
		SealCells int   `json:"sealCells"`
		SealBytes int64 `json:"sealBytes"`
	}
	if err := json.Unmarshal(genesisCell.Payload, &payload); err != nil {
		t.Fatalf("unmarshal genesis payload: %v", err)
	}
	if payload.SealCells != 3 || payload.SealBytes != 4096 {
		t.Fatalf("genesis payload limits = %d/%d, want 3/4096", payload.SealCells, payload.SealBytes)
	}
}

func TestOpenRejectsNegativeSealLimits_FR005(t *testing.T) {
	cases := []struct {
		name string
		opts *Options
	}{
		{name: "negative cells", opts: &Options{SealCells: -1}},
		{name: "negative bytes", opts: &Options{SealBytes: -1}},
		{name: "negative both", opts: &Options{SealCells: -3, SealBytes: -4096}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store, err := OpenMemory(testCase.opts)
			if err == nil {
				t.Fatalf("OpenMemory error = nil, want error")
			}
			if store != nil {
				t.Fatalf("OpenMemory store = %+v, want nil", store)
			}
			durableStore, err := Open(t.TempDir(), testCase.opts)
			if err == nil {
				t.Fatalf("Open error = nil, want error")
			}
			if durableStore != nil {
				t.Fatalf("Open store = %+v, want nil", durableStore)
			}
		})
	}
}

func TestOpenOptionsContractAndAppendCustomKind_FR011(t *testing.T) {
	verifyEchoPayload := func(candidateCell *Cell) error {
		if string(candidateCell.Payload) == `{"reject":true}` {
			return errors.New("rejected payload")
		}
		return nil
	}
	store, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "custom.echo", Version: 1, Prototype: struct {
			Hello string `json:"hello"`
		}{}, Verify: verifyEchoPayload},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	genesisID := store.leaf
	ref, err := store.Append("custom.echo", json.RawMessage(`{"hello":"world"}`))
	if err != nil {
		t.Fatalf("Append custom kind: %v", err)
	}
	if len(string(ref)) != 32 {
		t.Fatalf("ref length = %d, want 32", len(string(ref)))
	}
	appendedCell := store.byID[string(ref)]
	if appendedCell == nil {
		t.Fatalf("appended cell %q missing from byID", string(ref))
	}
	if appendedCell.Kind != "custom.echo" {
		t.Fatalf("appended kind = %q, want custom.echo", appendedCell.Kind)
	}
	if appendedCell.ParentID != genesisID {
		t.Fatalf("appended parent = %q, want genesis %q", appendedCell.ParentID, genesisID)
	}
	if store.posByID[appendedCell.ID] != 1 {
		t.Fatalf("appended position = %d, want 1", store.posByID[appendedCell.ID])
	}
	if string(appendedCell.Payload) != `{"hello":"world"}` {
		t.Fatalf("appended payload = %q, want exact raw payload", string(appendedCell.Payload))
	}
	if appendedCell.ContentHash != ComputeCellHash(appendedCell) {
		t.Fatalf("appended content hash = %q, want recomputed %q", appendedCell.ContentHash, ComputeCellHash(appendedCell))
	}
	if store.leaf != string(ref) || store.nextSeq != 2 || len(store.order) != 2 {
		t.Fatalf("store state leaf=%q nextSeq=%d order=%d, want appended leaf, 2, 2", store.leaf, store.nextSeq, len(store.order))
	}
}

func TestVerifierRejectionLeavesLeafUnchanged_FR012(t *testing.T) {
	rejectEveryCandidate := func(candidateCell *Cell) error {
		return errors.New("candidate rejected")
	}
	store, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "custom.reject", Version: 1, Prototype: struct {
			Key string `json:"key"`
		}{}, Verify: rejectEveryCandidate},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	leafBefore := store.leaf
	nextSeqBefore := store.nextSeq
	ref, err := store.Append("custom.reject", json.RawMessage(`{"key":"alpha"}`))
	if err == nil {
		t.Fatalf("Append error = nil, want verifier rejection")
	}
	if ref != "" {
		t.Fatalf("Append ref = %q, want empty", string(ref))
	}
	if store.leaf != leafBefore {
		t.Fatalf("leaf = %q, want unchanged %q", store.leaf, leafBefore)
	}
	if store.nextSeq != nextSeqBefore {
		t.Fatalf("nextSeq = %d, want unchanged %d", store.nextSeq, nextSeqBefore)
	}
	if len(store.order) != 1 || len(store.byID) != 1 {
		t.Fatalf("visible cells order=%d byID=%d, want 1/1", len(store.order), len(store.byID))
	}
}

func TestAppendRejectsUnregisteredKind_FR011(t *testing.T) {
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	leafBefore := store.leaf
	ref, err := store.Append("missing.kind", json.RawMessage(`{"key":"alpha"}`))
	if err == nil {
		t.Fatalf("Append error = nil, want unregistered kind error")
	}
	if ref != "" {
		t.Fatalf("Append ref = %q, want empty", string(ref))
	}
	if store.leaf != leafBefore || len(store.order) != 1 || len(store.byID) != 1 {
		t.Fatalf("store state changed leaf=%q order=%d byID=%d", store.leaf, len(store.order), len(store.byID))
	}
}

func TestAppendBatchChainsCells_FR009(t *testing.T) {
	store, err := OpenMemory(&Options{Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
		Key   string `json:"key"`
		Value int    `json:"value"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	genesisID := store.leaf
	refs, err := store.AppendBatch([]CellInput{
		{Kind: "note", Payload: json.RawMessage(`{"key":"first","value":1}`)},
		{Kind: "note", Payload: json.RawMessage(`{"key":"second","value":2}`)},
	})
	if err != nil {
		t.Fatalf("AppendBatch: %v", err)
	}
	if len(refs) != 2 {
		t.Fatalf("refs length = %d, want 2", len(refs))
	}
	firstCell := store.byID[string(refs[0])]
	secondCell := store.byID[string(refs[1])]
	if firstCell.ParentID != genesisID || store.posByID[firstCell.ID] != 1 {
		t.Fatalf("first cell parent/position = %q/%d, want genesis/1", firstCell.ParentID, store.posByID[firstCell.ID])
	}
	if secondCell.ParentID != string(refs[0]) || store.posByID[secondCell.ID] != 2 {
		t.Fatalf("second cell parent/position = %q/%d, want first/2", secondCell.ParentID, store.posByID[secondCell.ID])
	}
	if store.leaf != string(refs[1]) || store.nextSeq != 3 {
		t.Fatalf("store leaf/nextSeq = %q/%d, want second/3", store.leaf, store.nextSeq)
	}
}

func TestAppendBatchRejectsWholeBatchOnVerifierError_FR015(t *testing.T) {
	rejectMarkedPayload := func(candidateCell *Cell) error {
		if string(candidateCell.Payload) == `{"reject":true}` {
			return errors.New("rejected payload")
		}
		return nil
	}
	store, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "custom.guarded", Version: 1, Prototype: struct {
			Reject bool `json:"reject"`
		}{}, Verify: rejectMarkedPayload},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	leafBefore := store.leaf
	refs, err := store.AppendBatch([]CellInput{
		{Kind: "custom.guarded", Payload: json.RawMessage(`{"reject":false}`)},
		{Kind: "custom.guarded", Payload: json.RawMessage(`{"reject":true}`)},
	})
	if err == nil {
		t.Fatalf("AppendBatch error = nil, want verifier rejection")
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch refs = %v, want none", refs)
	}
	if store.leaf != leafBefore || store.nextSeq != 1 || len(store.order) != 1 || len(store.byID) != 1 {
		t.Fatalf("store state changed leaf=%q nextSeq=%d order=%d byID=%d", store.leaf, store.nextSeq, len(store.order), len(store.byID))
	}
}

func TestAppendRejectsUnresolvedDep_FR013(t *testing.T) {
	store, err := OpenMemory(&Options{Contracts: []Contract{{Name: "note", Version: 1, Prototype: struct {
		Key   string `json:"key"`
		Value int    `json:"value"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	leafBefore := store.leaf
	refs, err := store.AppendBatch([]CellInput{{
		Kind:    "note",
		Payload: json.RawMessage(`{"key":"alpha","value":1}`),
		Deps:    []Ref{Ref("ffffffffffffffffffffffffffffffff")},
	}})
	if err == nil {
		t.Fatalf("AppendBatch error = nil, want unresolved dep error")
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch refs = %v, want none", refs)
	}
	if store.leaf != leafBefore || len(store.order) != 1 {
		t.Fatalf("store state changed leaf=%q order=%d", store.leaf, len(store.order))
	}
}

func TestAppendRejectsSecondConsume_FR014(t *testing.T) {
	store, err := OpenMemory(&Options{Contracts: []Contract{{Name: "result", Version: 1, Prototype: struct {
		Key   string `json:"key"`
		Value int    `json:"value"`
	}{}}}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	targetRef, err := store.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	consumerRefs, err := store.AppendBatch([]CellInput{{
		Kind:     "result",
		Payload:  json.RawMessage(`{"key":"consumer","value":2}`),
		Deps:     []Ref{targetRef},
		Consumes: []Ref{targetRef},
	}})
	if err != nil {
		t.Fatalf("AppendBatch consuming cell: %v", err)
	}
	if !store.consumed[string(targetRef)] {
		t.Fatalf("target %q not marked consumed", string(targetRef))
	}
	leafBefore := store.leaf
	if leafBefore != string(consumerRefs[0]) {
		t.Fatalf("leaf = %q, want consumer %q", leafBefore, string(consumerRefs[0]))
	}
	secondRefs, err := store.AppendBatch([]CellInput{{
		Kind:     "result",
		Payload:  json.RawMessage(`{"key":"second-consumer","value":3}`),
		Consumes: []Ref{targetRef},
	}})
	if err == nil {
		t.Fatalf("second consume error = nil, want already consumed error")
	}
	if len(secondRefs) != 0 {
		t.Fatalf("second consume refs = %v, want none", secondRefs)
	}
	if store.leaf != leafBefore || len(store.order) != 3 {
		t.Fatalf("store state changed leaf=%q order=%d, want consumer leaf and 3 cells", store.leaf, len(store.order))
	}
}

func TestOpenMemoryCreatesNoFilesAndCloseRejectsOps_FR002(t *testing.T) {
	workingDir := t.TempDir()
	t.Chdir(workingDir)
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	ref, err := store.Set("alpha", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	appendedCell := store.byID[string(ref)]
	if appendedCell == nil {
		t.Fatalf("appended cell %q missing from byID", string(ref))
	}
	if string(appendedCell.Payload) != `{"key":"alpha","value":1}` {
		t.Fatalf("appended payload = %q, want exact raw payload", string(appendedCell.Payload))
	}
	entries, err := os.ReadDir(workingDir)
	if err != nil {
		t.Fatalf("ReadDir working dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("working dir entries = %v, want none", entries)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := store.Set("beta", json.RawMessage(`2`)); err == nil {
		t.Fatalf("Set after Close error = nil, want error")
	}
	if _, err := store.AppendBatch([]CellInput{{Kind: "note", Payload: json.RawMessage(`{"key":"beta","value":2}`)}}); err == nil {
		t.Fatalf("AppendBatch after Close error = nil, want error")
	}
	entries, err = os.ReadDir(workingDir)
	if err != nil {
		t.Fatalf("ReadDir working dir after Close: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("working dir entries after Close = %v, want none", entries)
	}
}

func TestShouldReturnErrDBClosedForNilDBWhenGetting_FR015(t *testing.T) {
	var nilDB *DB
	if _, _, err := nilDB.Get("k", GetOptions{}); !errors.Is(err, ErrDBClosed) {
		t.Fatalf("nil DB Get error = %v, want ErrDBClosed", err)
	}
	if err := nilDB.Close(); !errors.Is(err, ErrDBClosed) {
		t.Fatalf("nil DB Close error = %v, want ErrDBClosed", err)
	}
}

func parseGenesisPayloadForTest(t *testing.T, db *DB) genesisPayload {
	t.Helper()
	genesisCell := db.byID[db.order[0]]
	if genesisCell == nil {
		t.Fatal("genesis cell missing")
	}
	var payload genesisPayload
	if err := json.Unmarshal(genesisCell.Payload, &payload); err != nil {
		t.Fatalf("parse genesis payload: %v", err)
	}
	return payload
}

func TestShouldRecordDefaultPayloadLimitInGenesis_FR001_FR003(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	payload := parseGenesisPayloadForTest(t, db)
	if payload.MaxPayloadBytes != 16777216 {
		t.Fatalf("genesis payload limit = %d, want 16777216", payload.MaxPayloadBytes)
	}
}

func TestShouldRecordExplicitPayloadLimitInGenesis_FR003(t *testing.T) {
	db, err := OpenMemory(&Options{MaxPayloadBytes: 12345})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	payload := parseGenesisPayloadForTest(t, db)
	if payload.MaxPayloadBytes != 12345 {
		t.Fatalf("genesis payload limit = %d, want 12345", payload.MaxPayloadBytes)
	}
}

func TestShouldCreateStoreWithOneBytePayloadLimit_FR016(t *testing.T) {
	db, err := OpenMemory(&Options{MaxPayloadBytes: 1})
	if err != nil {
		t.Fatalf("OpenMemory with 1-byte limit: %v", err)
	}
	defer db.Close()
	payload := parseGenesisPayloadForTest(t, db)
	if payload.MaxPayloadBytes != 1 {
		t.Fatalf("genesis payload limit = %d, want 1", payload.MaxPayloadBytes)
	}
}

func TestShouldRejectNegativePayloadLimitWhenOpening_FR002(t *testing.T) {
	if _, err := OpenMemory(&Options{MaxPayloadBytes: -1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("OpenMemory negative limit error = %v, want ErrInvalidInput", err)
	}
	storeDir := filepath.Join(t.TempDir(), "store")
	if _, err := Open(storeDir, &Options{MaxPayloadBytes: -5}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Open negative limit error = %v, want ErrInvalidInput", err)
	}
	if _, err := os.Stat(storeDir); !os.IsNotExist(err) {
		t.Fatalf("store dir stat err = %v, want not exist", err)
	}
}

func TestShouldApplyForkWhenForkCellWriteFailsAfterManifestEdit_FR010(t *testing.T) {
	storeDir := t.TempDir()
	alphaPrototype := struct {
		Text string `json:"text"`
	}{}
	betaPrototype := struct {
		Text string `json:"text"`
	}{}
	gammaPrototype := struct {
		Count int `json:"count"`
	}{}
	initialContracts := []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: alphaPrototype},
		{Name: "fork.beta", Version: 1, Prototype: betaPrototype},
	}
	replacementContracts := []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: alphaPrototype},
		{Name: "fork.gamma", Version: 1, Prototype: gammaPrototype},
	}
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: initialContracts})
	alphaRef, err := db.Append("fork.alpha", json.RawMessage(`{"text":"a1"}`))
	if err != nil {
		t.Fatalf("Append fork.alpha: %v", err)
	}
	if _, err := db.Set("k", json.RawMessage(`"v1"`)); err != nil {
		t.Fatalf("Set k: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	readOnlyFile, err := os.Open(activePath)
	if err != nil {
		t.Fatalf("open active segment read-only: %v", err)
	}
	goodActiveFile := db.activeFile
	db.activeFile = readOnlyFile
	forkErr := db.Fork(alphaRef, replacementContracts)
	readOnlyFile.Close()
	db.activeFile = goodActiveFile
	if !errors.Is(forkErr, ErrStoreIO) {
		t.Fatalf("Fork error = %v, want ErrStoreIO", forkErr)
	}
	if db.leaf != string(alphaRef) {
		t.Fatalf("leaf after failed fork cell write = %q, want fork source %q", db.leaf, alphaRef)
	}
	if _, err := db.Append("fork.gamma", json.RawMessage(`{"count":9}`)); err != nil {
		t.Fatalf("Append fork.gamma after failed fork cell write: %v", err)
	}
	if _, err := db.Append("fork.beta", json.RawMessage(`{"text":"b2"}`)); err == nil {
		t.Fatal("Append fork.beta after failed fork cell write succeeded, want unregistered error")
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{Contracts: replacementContracts})
	defer reopenedDB.Close()
	if _, err := reopenedDB.Append("fork.gamma", json.RawMessage(`{"count":10}`)); err != nil {
		t.Fatalf("Append fork.gamma after reopen: %v", err)
	}
	if _, err := reopenedDB.Append("fork.beta", json.RawMessage(`{"text":"b3"}`)); err == nil {
		t.Fatal("Append fork.beta after reopen succeeded, want unregistered error")
	}
}
