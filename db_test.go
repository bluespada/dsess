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
	if genesisCell.Seq != 0 {
		t.Fatalf("genesis seq = %d, want 0", genesisCell.Seq)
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
	ref, err := store.Append(kvSetKind, json.RawMessage(`{"key":"alpha","value":1}`))
	if err != nil {
		t.Fatalf("Append on Open store: %v", err)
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

func TestRegisterKindAndAppendCustomKind_FR011(t *testing.T) {
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	if err := store.RegisterKind("", nil); err == nil {
		t.Fatalf("RegisterKind empty name error = nil, want error")
	}
	if err := store.RegisterKind(kvSetKind, nil); err == nil {
		t.Fatalf("RegisterKind builtin duplicate error = nil, want error")
	}
	verifyEchoPayload := func(candidateCell *Cell) error {
		if string(candidateCell.Payload) == `{"reject":true}` {
			return errors.New("rejected payload")
		}
		return nil
	}
	if err := store.RegisterKind("custom.echo", verifyEchoPayload); err != nil {
		t.Fatalf("RegisterKind custom kind: %v", err)
	}
	if err := store.RegisterKind("custom.echo", nil); err == nil {
		t.Fatalf("RegisterKind duplicate error = nil, want error")
	}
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
	if appendedCell.Seq != 1 {
		t.Fatalf("appended seq = %d, want 1", appendedCell.Seq)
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
	children := store.children[genesisID]
	if len(children) != 1 || children[0] != string(ref) {
		t.Fatalf("genesis children = %v, want [%s]", children, string(ref))
	}
}

func TestVerifierRejectionLeavesLeafUnchanged_FR012(t *testing.T) {
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	rejectEveryCandidate := func(candidateCell *Cell) error {
		return errors.New("candidate rejected")
	}
	if err := store.RegisterKind("custom.reject", rejectEveryCandidate); err != nil {
		t.Fatalf("RegisterKind: %v", err)
	}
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
	if len(store.children[leafBefore]) != 0 {
		t.Fatalf("leaf children = %v, want none", store.children[leafBefore])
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
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	genesisID := store.leaf
	refs, err := store.AppendBatch([]CellInput{
		{Kind: kvSetKind, Payload: json.RawMessage(`{"key":"first","value":1}`)},
		{Kind: kvSetKind, Payload: json.RawMessage(`{"key":"second","value":2}`)},
	})
	if err != nil {
		t.Fatalf("AppendBatch: %v", err)
	}
	if len(refs) != 2 {
		t.Fatalf("refs length = %d, want 2", len(refs))
	}
	firstCell := store.byID[string(refs[0])]
	secondCell := store.byID[string(refs[1])]
	if firstCell.ParentID != genesisID || firstCell.Seq != 1 {
		t.Fatalf("first cell parent/seq = %q/%d, want genesis/1", firstCell.ParentID, firstCell.Seq)
	}
	if secondCell.ParentID != string(refs[0]) || secondCell.Seq != 2 {
		t.Fatalf("second cell parent/seq = %q/%d, want first/2", secondCell.ParentID, secondCell.Seq)
	}
	if store.leaf != string(refs[1]) || store.nextSeq != 3 {
		t.Fatalf("store leaf/nextSeq = %q/%d, want second/3", store.leaf, store.nextSeq)
	}
}

func TestAppendBatchRejectsWholeBatchOnVerifierError_FR015(t *testing.T) {
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	rejectMarkedPayload := func(candidateCell *Cell) error {
		if string(candidateCell.Payload) == `{"reject":true}` {
			return errors.New("rejected payload")
		}
		return nil
	}
	if err := store.RegisterKind("custom.guarded", rejectMarkedPayload); err != nil {
		t.Fatalf("RegisterKind: %v", err)
	}
	leafBefore := store.leaf
	refs, err := store.AppendBatch([]CellInput{
		{Kind: kvSetKind, Payload: json.RawMessage(`{"key":"first","value":1}`)},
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
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	leafBefore := store.leaf
	refs, err := store.AppendBatch([]CellInput{{
		Kind:    kvSetKind,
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
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	targetRef, err := store.Append(kvSetKind, json.RawMessage(`{"key":"target","value":1}`))
	if err != nil {
		t.Fatalf("Append target: %v", err)
	}
	consumerRefs, err := store.AppendBatch([]CellInput{{
		Kind:     kvSetKind,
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
		Kind:     kvSetKind,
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
	ref, err := store.Append(kvSetKind, json.RawMessage(`{"key":"alpha","value":1}`))
	if err != nil {
		t.Fatalf("Append: %v", err)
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
	if _, err := store.Append(kvSetKind, json.RawMessage(`{"key":"beta","value":2}`)); err == nil {
		t.Fatalf("Append after Close error = nil, want error")
	}
	if _, err := store.AppendBatch([]CellInput{{Kind: kvSetKind, Payload: json.RawMessage(`{"key":"beta","value":2}`)}}); err == nil {
		t.Fatalf("AppendBatch after Close error = nil, want error")
	}
	if err := store.RegisterKind("post.close", nil); err == nil {
		t.Fatalf("RegisterKind after Close error = nil, want error")
	}
	entries, err = os.ReadDir(workingDir)
	if err != nil {
		t.Fatalf("ReadDir working dir after Close: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("working dir entries after Close = %v, want none", entries)
	}
}
