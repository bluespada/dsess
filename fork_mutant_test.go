package dsess

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type forkAlphaPayload struct {
	Text string `json:"text"`
}

type forkBetaPayload struct {
	Text string `json:"text"`
}

type forkGammaPayload struct {
	Count int `json:"count"`
}

type forkAlphaCountPayload struct {
	Count int `json:"count"`
}

func TestShouldForkAtOlderRefWhenForkStartsNewLevel_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	firstRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	secondRef, err := db.Set("beta", json.RawMessage(`"two"`))
	if err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	activeBeforeFork := db.activeSegment
	sealedBefore, err := os.ReadDir(filepath.Join(storeDir, "segments"))
	if err != nil {
		t.Fatalf("ReadDir segments before fork: %v", err)
	}
	if len(sealedBefore) != 0 {
		t.Fatalf("sealed segment count before fork = %d, want 0", len(sealedBefore))
	}
	if err := db.Fork(firstRef, nil); err != nil {
		t.Fatalf("Fork at older ref: %v", err)
	}
	if db.leaf != string(firstRef) {
		t.Fatalf("leaf after fork = %q, want source %q", db.leaf, string(firstRef))
	}
	if db.activeSegment == activeBeforeFork {
		t.Fatalf("active segment after fork = %q, want new segment different from %q", db.activeSegment, activeBeforeFork)
	}
	assertVersion7SegmentNameForTest(t, db.activeSegment)
	sealedAfter, err := os.ReadDir(filepath.Join(storeDir, "segments"))
	if err != nil {
		t.Fatalf("ReadDir segments after fork: %v", err)
	}
	if len(sealedAfter) != 1 || sealedAfter[0].Name() != activeBeforeFork {
		t.Fatalf("sealed segments after fork = %v, want only %q", sealedAfter, activeBeforeFork)
	}
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	if filepath.Base(activePath) != db.activeSegment {
		t.Fatalf("active file basename = %q, want new active segment %q", filepath.Base(activePath), db.activeSegment)
	}
	activeBytes, err := os.ReadFile(activePath)
	if err != nil {
		t.Fatalf("read active segment after fork: %v", err)
	}
	lines := splitNonEmptyLines(activeBytes)
	if len(lines) != 2 {
		t.Fatalf("active segment line count after fork = %d, want fork cell line and commit marker", len(lines))
	}
	var firstLine activeLine
	if err := json.Unmarshal(lines[0], &firstLine); err != nil {
		t.Fatalf("parse first active line: %v", err)
	}
	forkCellLine := firstLine.Cell
	if forkCellLine.Kind != "fork" {
		t.Fatalf("first cell in new segment kind = %q, want fork", forkCellLine.Kind)
	}
	var forkPayloadValue forkPayload
	if err := json.Unmarshal(forkCellLine.Payload, &forkPayloadValue); err != nil {
		t.Fatalf("unmarshal fork payload: %v", err)
	}
	if forkPayloadValue.LevelID != strings.TrimSuffix(db.activeSegment, ".jsonl") {
		t.Fatalf("fork levelId = %q, want trimmed active segment %q", forkPayloadValue.LevelID, db.activeSegment)
	}
	if forkPayloadValue.FromRef != string(firstRef) || forkPayloadValue.FromSeq != db.byID[string(firstRef)].Seq {
		t.Fatalf("fork source = %q/%q, want first ref seq", forkPayloadValue.FromRef, forkPayloadValue.FromSeq)
	}
	if len(forkPayloadValue.Contracts) != 6 || forkPayloadValue.Contracts[1].Name != "fork" {
		t.Fatalf("fork header contracts = %+v, want 6 builtin contracts with fork at index 1", forkPayloadValue.Contracts)
	}
	if db.posByID[forkCellLine.ID] != 3 {
		t.Fatalf("fork cell position = %d, want 3 after genesis and two sets", db.posByID[forkCellLine.ID])
	}
	thirdRef, err := db.Set("gamma", json.RawMessage(`"three"`))
	if err != nil {
		t.Fatalf("Set gamma after fork: %v", err)
	}
	appendedCell := db.byID[string(thirdRef)]
	if appendedCell == nil {
		t.Fatalf("appended cell %s missing after fork", thirdRef)
	}
	if appendedCell.ParentID != string(firstRef) || db.posByID[appendedCell.ID] != 4 {
		t.Fatalf("appended cell parent/position = %q/%d, want source first ref and 4", appendedCell.ParentID, db.posByID[appendedCell.ID])
	}
	_ = secondRef
	if err := db.Close(); err != nil {
		t.Fatalf("Close after fork: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	if reopenedDB.leaf != string(thirdRef) {
		t.Fatalf("leaf after reopen = %q, want appended gamma cell %q", reopenedDB.leaf, string(thirdRef))
	}
	value, ok, err := reopenedDB.Get("alpha", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha after reopen = %s, %v, %v, want \"one\"", value, ok, err)
	}
	value, ok, err = reopenedDB.Get("beta", GetOptions{})
	if err != nil || ok {
		t.Fatalf("Get beta after reopen = %s, %v, %v, want absent from forked leaf path", value, ok, err)
	}
}

func TestShouldForkLeafWhenSelectionIsNil_FR011(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBeforeFork, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.ForkLeaf(nil); err != nil {
		t.Fatalf("ForkLeaf nil selection: %v", err)
	}
	if db.leaf != string(leafBeforeFork) {
		t.Fatalf("leaf after ForkLeaf = %q, want unchanged leaf %q", db.leaf, string(leafBeforeFork))
	}
	forkCell := db.byID[db.order[len(db.order)-1]]
	if forkCell == nil || forkCell.Kind != "fork" {
		t.Fatalf("last cell after ForkLeaf = %+v, want fork cell", forkCell)
	}
	var forkPayloadValue forkPayload
	if err := json.Unmarshal(forkCell.Payload, &forkPayloadValue); err != nil {
		t.Fatalf("unmarshal fork payload: %v", err)
	}
	if forkPayloadValue.FromRef != string(leafBeforeFork) || forkPayloadValue.FromSeq != db.byID[string(leafBeforeFork)].Seq {
		t.Fatalf("ForkLeaf source = %q/%q, want leaf ref seq", forkPayloadValue.FromRef, forkPayloadValue.FromSeq)
	}
	assertVersion7SegmentNameForTest(t, forkPayloadValue.LevelID+".jsonl")
	if len(forkPayloadValue.Contracts) != 6 {
		t.Fatalf("ForkLeaf header contract count = %d, want 6 builtin contracts", len(forkPayloadValue.Contracts))
	}
	if db.posByID[forkCell.ID] != 2 || db.nextSeq != 3 {
		t.Fatalf("fork cell position/nextSeq = %d/%d, want 2/3", db.posByID[forkCell.ID], db.nextSeq)
	}
	nextRef, err := db.Set("beta", json.RawMessage(`"two"`))
	if err != nil {
		t.Fatalf("Set beta after ForkLeaf: %v", err)
	}
	appendedCell := db.byID[string(nextRef)]
	if appendedCell == nil || appendedCell.ParentID != string(leafBeforeFork) || db.posByID[appendedCell.ID] != 3 {
		t.Fatalf("appended cell after ForkLeaf = %+v, want parent leaf ref and seq 3", appendedCell)
	}
}

func TestShouldRecordReplacementContractsWhenForkSuppliesThem_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.beta", Version: 1, Prototype: forkBetaPayload{}},
	}})
	defer db.Close()
	alphaRef, err := db.Append("fork.alpha", json.RawMessage(`{"text":"a1"}`))
	if err != nil {
		t.Fatalf("Append fork.alpha: %v", err)
	}
	betaRef, err := db.Append("fork.beta", json.RawMessage(`{"text":"b2"}`))
	if err != nil {
		t.Fatalf("Append fork.beta: %v", err)
	}
	if err := db.ForkLeaf([]Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.gamma", Version: 1, Prototype: forkGammaPayload{}},
	}); err != nil {
		t.Fatalf("ForkLeaf replacement contracts: %v", err)
	}
	if db.leaf != string(betaRef) {
		t.Fatalf("leaf after replacement fork = %q, want beta cell %q", db.leaf, string(betaRef))
	}
	forkCell := db.byID[db.order[len(db.order)-1]]
	if forkCell == nil || forkCell.Kind != "fork" {
		t.Fatalf("last cell after replacement fork = %+v, want fork cell", forkCell)
	}
	var forkPayloadValue forkPayload
	if err := json.Unmarshal(forkCell.Payload, &forkPayloadValue); err != nil {
		t.Fatalf("unmarshal fork payload: %v", err)
	}
	if len(forkPayloadValue.Contracts) != 8 {
		t.Fatalf("replacement header contract count = %d, want 8", len(forkPayloadValue.Contracts))
	}
	if forkPayloadValue.Contracts[2].Name != "fork.alpha" || forkPayloadValue.Contracts[3].Name != "fork.gamma" {
		t.Fatalf("replacement header contracts[2..3] = %q/%q, want fork.alpha/fork.gamma", forkPayloadValue.Contracts[2].Name, forkPayloadValue.Contracts[3].Name)
	}
	if forkPayloadValue.Contracts[7].Name != "position" {
		t.Fatalf("replacement header contracts[7] = %q, want position", forkPayloadValue.Contracts[7].Name)
	}
	gammaRef, err := db.Append("fork.gamma", json.RawMessage(`{"count":7}`))
	if err != nil {
		t.Fatalf("Append new fork.gamma after replacement fork: %v", err)
	}
	gammaCell := db.byID[string(gammaRef)]
	if gammaCell == nil || gammaCell.ParentID != string(betaRef) || db.posByID[gammaCell.ID] != 4 {
		t.Fatalf("gamma cell = %+v, want parent beta cell and seq 4", gammaCell)
	}
	newAlphaRef, err := db.Append("fork.alpha", json.RawMessage(`{"text":"a2"}`))
	if err != nil {
		t.Fatalf("Append retained fork.alpha after replacement fork: %v", err)
	}
	leafBeforeBetaAttempt := db.leaf
	orderBeforeBetaAttempt := len(db.order)
	removedRef, err := db.Append("fork.beta", json.RawMessage(`{"text":"b3"}`))
	if err == nil {
		t.Fatal("Append removed fork.beta after replacement fork succeeded, want unregistered error")
	}
	if removedRef != "" {
		t.Fatalf("removed kind append ref = %q, want empty", string(removedRef))
	}
	if !strings.Contains(err.Error(), `"fork.beta"`) || !strings.Contains(err.Error(), "is not registered") {
		t.Fatalf("removed kind append error = %v, want fork.beta not registered", err)
	}
	if db.leaf != leafBeforeBetaAttempt || db.leaf != string(newAlphaRef) || len(db.order) != orderBeforeBetaAttempt {
		t.Fatalf("state changed after removed kind append leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), string(newAlphaRef), orderBeforeBetaAttempt)
	}
	snapshotForkErr := db.Fork(alphaRef, nil)
	if snapshotForkErr == nil || !strings.Contains(snapshotForkErr.Error(), "supply replacement contracts") {
		t.Fatalf("snapshot fork with unavailable beta error = %v, want supply replacement contracts direction", snapshotForkErr)
	}
	if errors.Is(snapshotForkErr, ErrKindGenesisMismatch) {
		t.Fatalf("snapshot fork unavailable error = %v, want plain error not ErrKindGenesisMismatch", snapshotForkErr)
	}
	if db.leaf != string(newAlphaRef) || len(db.order) != orderBeforeBetaAttempt {
		t.Fatalf("state changed after unavailable snapshot fork leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), string(newAlphaRef), orderBeforeBetaAttempt)
	}
}

func TestShouldRejectReplacementWhenChangedHashKeepsVersion_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
	}})
	defer db.Close()
	targetRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	leafBeforeFork := db.leaf
	activeBeforeFork := db.activeSegment
	snapshotBefore := snapshotStoreFilesForTest(t, storeDir)
	forkErr := db.Fork(targetRef, []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaCountPayload{}},
	})
	if !errors.Is(forkErr, ErrKindGenesisMismatch) {
		t.Fatalf("same-version hash change fork error = %v, want ErrKindGenesisMismatch", forkErr)
	}
	if !strings.Contains(forkErr.Error(), `"fork.alpha"`) {
		t.Fatalf("same-version hash change fork error = %v, want it to name fork.alpha", forkErr)
	}
	if db.leaf != leafBeforeFork || db.activeSegment != activeBeforeFork || len(db.order) != 2 {
		t.Fatalf("state changed after rejected fork leaf=%q active=%q order=%d, want %q/%q/2", db.leaf, db.activeSegment, len(db.order), leafBeforeFork, activeBeforeFork)
	}
	snapshotAfter := snapshotStoreFilesForTest(t, storeDir)
	if !reflect.DeepEqual(snapshotBefore, snapshotAfter) {
		t.Fatalf("store files changed after rejected replacement fork: before %#v, after %#v", snapshotBefore, snapshotAfter)
	}
	if err := db.Fork(targetRef, []Contract{
		{Name: "fork.alpha", Version: 2, Prototype: forkAlphaCountPayload{}},
	}); err != nil {
		t.Fatalf("greater-version replacement fork: %v", err)
	}
	if db.leaf != string(targetRef) {
		t.Fatalf("leaf after greater-version fork = %q, want target %q", db.leaf, string(targetRef))
	}
	versionedRef, err := db.Append("fork.alpha", json.RawMessage(`{"count":5}`))
	if err != nil {
		t.Fatalf("Append fork.alpha v2 payload after greater-version fork: %v", err)
	}
	if db.byID[string(versionedRef)] == nil {
		t.Fatalf("versioned fork.alpha cell %s missing", versionedRef)
	}
}

func TestShouldApplySnapshotContractsWhenForkingAtOlderRefAfterReplacementFork_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.beta", Version: 1, Prototype: forkBetaPayload{}},
	}})
	alphaRef, err := db.Append("fork.alpha", json.RawMessage(`{"text":"a1"}`))
	if err != nil {
		t.Fatalf("Append fork.alpha: %v", err)
	}
	betaRef, err := db.Append("fork.beta", json.RawMessage(`{"text":"b2"}`))
	if err != nil {
		t.Fatalf("Append fork.beta: %v", err)
	}
	if err := db.ForkLeaf([]Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.beta", Version: 1, Prototype: forkBetaPayload{}},
		{Name: "fork.gamma", Version: 1, Prototype: forkGammaPayload{}},
	}); err != nil {
		t.Fatalf("ForkLeaf replacement contracts: %v", err)
	}
	gammaRef, err := db.Append("fork.gamma", json.RawMessage(`{"count":4}`))
	if err != nil {
		t.Fatalf("Append fork.gamma after replacement fork: %v", err)
	}
	gammaCell := db.byID[string(gammaRef)]
	if gammaCell == nil || gammaCell.ParentID != string(betaRef) || db.posByID[gammaCell.ID] != 4 {
		t.Fatalf("gamma cell = %+v, want parent beta cell and seq 4", gammaCell)
	}
	if err := db.Fork(alphaRef, nil); err != nil {
		t.Fatalf("snapshot Fork at older alpha ref: %v", err)
	}
	if db.leaf != string(alphaRef) {
		t.Fatalf("leaf after snapshot fork = %q, want alpha source %q", db.leaf, string(alphaRef))
	}
	forkCell := db.byID[db.order[len(db.order)-1]]
	if forkCell == nil || forkCell.Kind != "fork" || db.posByID[forkCell.ID] != 5 {
		t.Fatalf("snapshot fork cell = %+v, want fork cell at position 5", forkCell)
	}
	var forkPayloadValue forkPayload
	if err := json.Unmarshal(forkCell.Payload, &forkPayloadValue); err != nil {
		t.Fatalf("unmarshal snapshot fork payload: %v", err)
	}
	if forkPayloadValue.FromRef != string(alphaRef) || forkPayloadValue.FromSeq != db.byID[string(alphaRef)].Seq {
		t.Fatalf("snapshot fork source = %q/%q, want alpha ref seq", forkPayloadValue.FromRef, forkPayloadValue.FromSeq)
	}
	if len(forkPayloadValue.Contracts) != 8 {
		t.Fatalf("snapshot header contract count = %d, want 8 genesis-era contracts", len(forkPayloadValue.Contracts))
	}
	if forkPayloadValue.Contracts[2].Name != "fork.alpha" || forkPayloadValue.Contracts[3].Name != "fork.beta" || forkPayloadValue.Contracts[4].Name != "genesis" {
		t.Fatalf("snapshot header contracts[2..4] = %q/%q/%q, want fork.alpha/fork.beta/genesis without fork.gamma", forkPayloadValue.Contracts[2].Name, forkPayloadValue.Contracts[3].Name, forkPayloadValue.Contracts[4].Name)
	}
	removedGammaRef, err := db.Append("fork.gamma", json.RawMessage(`{"count":9}`))
	if err == nil {
		t.Fatal("Append fork.gamma after snapshot fork succeeded, want unregistered error")
	}
	if removedGammaRef != "" || !strings.Contains(err.Error(), "is not registered") {
		t.Fatalf("gamma append after snapshot fork ref/error = %q/%v, want empty ref and not registered", string(removedGammaRef), err)
	}
	newBetaRef, err := db.Append("fork.beta", json.RawMessage(`{"text":"b-new"}`))
	if err != nil {
		t.Fatalf("Append snapshot fork.beta after snapshot fork: %v", err)
	}
	newBetaCell := db.byID[string(newBetaRef)]
	if newBetaCell == nil || newBetaCell.ParentID != string(alphaRef) || db.posByID[newBetaCell.ID] != 6 {
		t.Fatalf("new beta cell = %+v, want parent alpha source and position 6", newBetaCell)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close after snapshot fork: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.beta", Version: 1, Prototype: forkBetaPayload{}},
	}})
	defer reopenedDB.Close()
	if reopenedDB.leaf != string(newBetaRef) {
		t.Fatalf("leaf after snapshot fork reopen = %q, want new beta cell %q", reopenedDB.leaf, string(newBetaRef))
	}
}

func TestShouldMatchLatestForkContractsWhenReopeningAfterReplacementFork_FR003_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
	}})
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.ForkLeaf([]Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.gamma", Version: 1, Prototype: forkGammaPayload{}},
	}); err != nil {
		t.Fatalf("ForkLeaf replacement contracts: %v", err)
	}
	gammaRef, err := db.Append("fork.gamma", json.RawMessage(`{"count":3}`))
	if err != nil {
		t.Fatalf("Append fork.gamma after replacement fork: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close after replacement fork: %v", err)
	}
	preflightErr := ValidateGenesisContracts(storeDir, []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
	})
	if !errors.Is(preflightErr, ErrKindGenesisMismatch) {
		t.Fatalf("genesis-only preflight after replacement fork error = %v, want ErrKindGenesisMismatch", preflightErr)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.gamma", Version: 1, Prototype: forkGammaPayload{}},
	}})
	if reopenedDB.leaf != string(gammaRef) {
		t.Fatalf("leaf after replacement-contract reopen = %q, want gamma cell %q", reopenedDB.leaf, string(gammaRef))
	}
	if err := reopenedDB.Close(); err != nil {
		t.Fatalf("Close replacement-contract reopen: %v", err)
	}
	snapshotBefore := snapshotStoreFilesForTest(t, storeDir)
	rejectedDB, err := Open(storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
	}})
	if rejectedDB != nil {
		rejectedDB.Close()
		t.Fatalf("genesis-only reopen DB = %+v, want nil", rejectedDB)
	}
	if !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("genesis-only reopen error = %v, want ErrKindGenesisMismatch", err)
	}
	snapshotAfter := snapshotStoreFilesForTest(t, storeDir)
	if !reflect.DeepEqual(snapshotBefore, snapshotAfter) {
		t.Fatalf("store files changed after genesis-only reopen rejection: before %#v, after %#v", snapshotBefore, snapshotAfter)
	}
}

func TestShouldCreateNoNewFileWhenRewinding_FR012(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	defer db.Close()
	firstRef, err := db.Set("alpha", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if _, err := db.Set("beta", json.RawMessage(`"two"`)); err != nil {
		t.Fatalf("Set beta: %v", err)
	}
	activeBeforeRewind := db.activeSegment
	sealedBefore, err := os.ReadDir(filepath.Join(storeDir, "segments"))
	if err != nil {
		t.Fatalf("ReadDir segments before rewind: %v", err)
	}
	activeBeforeEntries, err := os.ReadDir(filepath.Join(storeDir, "active"))
	if err != nil {
		t.Fatalf("ReadDir active before rewind: %v", err)
	}
	if len(sealedBefore) != 0 || len(activeBeforeEntries) != 1 {
		t.Fatalf("file counts before rewind sealed/active = %d/%d, want 0/1", len(sealedBefore), len(activeBeforeEntries))
	}
	if err := db.Rewind(firstRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	sealedAfter, err := os.ReadDir(filepath.Join(storeDir, "segments"))
	if err != nil {
		t.Fatalf("ReadDir segments after rewind: %v", err)
	}
	activeAfterEntries, err := os.ReadDir(filepath.Join(storeDir, "active"))
	if err != nil {
		t.Fatalf("ReadDir active after rewind: %v", err)
	}
	if len(sealedAfter) != 0 || len(activeAfterEntries) != 1 {
		t.Fatalf("file counts after rewind sealed/active = %d/%d, want 0/1", len(sealedAfter), len(activeAfterEntries))
	}
	if db.activeSegment != activeBeforeRewind {
		t.Fatalf("active segment after rewind = %q, want unchanged %q", db.activeSegment, activeBeforeRewind)
	}
	if db.leaf != string(firstRef) {
		t.Fatalf("leaf after rewind = %q, want first ref %q", db.leaf, string(firstRef))
	}
	lastCell := db.byID[db.order[len(db.order)-1]]
	if lastCell == nil || lastCell.Kind != "position" {
		t.Fatalf("last cell after rewind = %+v, want position cell", lastCell)
	}
	if len(db.order) != 4 {
		t.Fatalf("cell count after rewind = %d, want 4", len(db.order))
	}
}

func TestShouldReopenWithManifestForkContractsWhenForkCellIsMissing_FR003_FR010(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.beta", Version: 1, Prototype: forkBetaPayload{}},
	}})
	alphaRef, err := db.Append("fork.alpha", json.RawMessage(`{"text":"a1"}`))
	if err != nil {
		t.Fatalf("Append fork.alpha: %v", err)
	}
	if _, err := db.Set("alpha", json.RawMessage(`"one"`)); err != nil {
		t.Fatalf("Set alpha: %v", err)
	}
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment before manifest fork edit: %v", err)
	}
	replacementSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.gamma", Version: 1, Prototype: forkGammaPayload{}},
	})
	levelID := strings.TrimSuffix(db.activeSegment, ".jsonl")
	forkEdit := manifestEdit{
		Type:      "fork",
		Segment:   db.activeSegment,
		LevelID:   levelID,
		FromRef:   string(alphaRef),
		FromSeq:   db.byID[string(alphaRef)].Seq,
		Contracts: replacementSet.stored,
	}
	if err := appendManifestEdit(db, forkEdit); err != nil {
		t.Fatalf("appendManifestEdit fork edit: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close after manifest fork edit: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.gamma", Version: 1, Prototype: forkGammaPayload{}},
	}})
	if reopenedDB.leaf != string(alphaRef) {
		t.Fatalf("leaf after crash-window reopen = %q, want fork source %q", reopenedDB.leaf, string(alphaRef))
	}
	if len(reopenedDB.storedContracts) != 8 || reopenedDB.storedContracts[3].Name != "fork.gamma" {
		t.Fatalf("crash-window stored contracts = %+v, want 8 contracts with fork.gamma at index 3", reopenedDB.storedContracts)
	}
	if reopenedDB.storedContracts[3].Hash != findStoredContractForTest(t, replacementSet, "fork.gamma").Hash {
		t.Fatalf("crash-window fork.gamma hash = %q, want manifest edit hash %q", reopenedDB.storedContracts[3].Hash, findStoredContractForTest(t, replacementSet, "fork.gamma").Hash)
	}
	gammaRef, err := reopenedDB.Append("fork.gamma", json.RawMessage(`{"count":9}`))
	if err != nil {
		t.Fatalf("Append fork.gamma after crash-window reopen: %v", err)
	}
	gammaCell := reopenedDB.byID[string(gammaRef)]
	if gammaCell == nil || gammaCell.ParentID != string(alphaRef) || reopenedDB.posByID[gammaCell.ID] != 3 {
		t.Fatalf("gamma cell after crash-window reopen = %+v, want parent alpha source and position 3", gammaCell)
	}
	removedBetaRef, err := reopenedDB.Append("fork.beta", json.RawMessage(`{"text":"b2"}`))
	if err == nil {
		t.Fatal("Append removed fork.beta after crash-window reopen succeeded, want unregistered error")
	}
	if removedBetaRef != "" || !strings.Contains(err.Error(), "is not registered") {
		t.Fatalf("beta append after crash-window reopen ref/error = %q/%v, want empty ref and not registered", string(removedBetaRef), err)
	}
	if err := reopenedDB.Close(); err != nil {
		t.Fatalf("Close after crash-window appends: %v", err)
	}
	secondReopenDB := openDurableDBForTest(t, storeDir, &Options{Contracts: []Contract{
		{Name: "fork.alpha", Version: 1, Prototype: forkAlphaPayload{}},
		{Name: "fork.gamma", Version: 1, Prototype: forkGammaPayload{}},
	}})
	defer secondReopenDB.Close()
	if secondReopenDB.leaf != string(gammaRef) {
		t.Fatalf("leaf after second crash-window reopen = %q, want gamma cell superseding manifest fork %q", secondReopenDB.leaf, string(gammaRef))
	}
}

func TestShouldRejectGenericAppendOfForkKind_FR014(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("fork", json.RawMessage(`{"levelId":"00000000-0000-7000-8000-000000000000","fromRef":"abc","fromSeq":0,"contracts":[]}`))
	if err == nil {
		t.Fatal("Append fork succeeded, want reserved error")
	}
	if ref != "" {
		t.Fatalf("Append fork ref = %q, want empty", string(ref))
	}
	if !strings.Contains(err.Error(), `"fork"`) {
		t.Fatalf("Append fork error = %v, want it to name fork", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed after generic fork append leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectForkContractNameWhenDeclaredByCaller_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "fork", Version: 1, Prototype: forkAlphaPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "fork" is reserved for a builtin kind`) {
		t.Fatalf("canonicalize reserved fork error = %v, want reserved builtin", err)
	}
}
