package dsess

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShouldConsumeCellWhenRefExists_FR013_FR014(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	targetRef, err := db.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	consumeRef, err := db.Consume(targetRef)
	if err != nil {
		t.Fatalf("Consume target: %v", err)
	}
	if consumeRef == "" || consumeRef == targetRef {
		t.Fatalf("consume ref = %q, want a new non-empty ref", string(consumeRef))
	}
	if db.leaf != string(consumeRef) {
		t.Fatalf("leaf = %q, want consume ref %q", db.leaf, string(consumeRef))
	}
	consumeCell := db.byID[string(consumeRef)]
	if consumeCell == nil {
		t.Fatalf("consume cell %s missing", consumeRef)
	}
	if consumeCell.Kind != "consume" {
		t.Fatalf("consume cell kind = %q, want consume", consumeCell.Kind)
	}
	if len(consumeCell.Consumes) != 1 || consumeCell.Consumes[0] != targetRef {
		t.Fatalf("consume cell consumes = %v, want [%s]", consumeCell.Consumes, targetRef)
	}
	var payload consumePayload
	if err := json.Unmarshal(consumeCell.Payload, &payload); err != nil {
		t.Fatalf("unmarshal consume payload: %v", err)
	}
	if payload.Ref != string(targetRef) {
		t.Fatalf("consume payload ref = %q, want %q", payload.Ref, string(targetRef))
	}
	hits, err := db.Find(FindQuery{Kind: "kv.set", IncludeConsumed: true})
	if err != nil {
		t.Fatalf("Find kv.set: %v", err)
	}
	if len(hits) != 1 || hits[0].Ref != targetRef {
		t.Fatalf("Find kv.set hits = %v, want only target %s", hits, targetRef)
	}
}

func TestShouldRejectConsumeWhenRefIsEmpty_FR013(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Consume("")
	if err == nil {
		t.Fatal("Consume empty ref succeeded, want error")
	}
	if ref != "" {
		t.Fatalf("Consume empty ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectConsumeWhenRefDoesNotExist_FR013(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Consume(Ref("missing00000000000000000000000000"))
	if err == nil {
		t.Fatal("Consume missing ref succeeded, want error")
	}
	if ref != "" {
		t.Fatalf("Consume missing ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectSecondConsumeWhenRefAlreadyConsumed_FR013(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	targetRef, err := db.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	if _, err := db.Consume(targetRef); err != nil {
		t.Fatalf("first Consume: %v", err)
	}
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Consume(targetRef)
	if err == nil {
		t.Fatal("second Consume succeeded, want error")
	}
	if ref != "" {
		t.Fatalf("second Consume ref = %q, want empty", string(ref))
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectSecondConsumeAfterReopenWhenRefAlreadyConsumed_FR013(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, nil)
	targetRef, err := db.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	consumeRef, err := db.Consume(targetRef)
	if err != nil {
		t.Fatalf("Consume target: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableDBForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	ref, err := reopenedDB.Consume(targetRef)
	if err == nil {
		t.Fatal("second Consume after reopen succeeded, want error")
	}
	if ref != "" {
		t.Fatalf("second Consume after reopen ref = %q, want empty", string(ref))
	}
	if reopenedDB.leaf != string(consumeRef) {
		t.Fatalf("leaf after reopen = %q, want consume ref %q", reopenedDB.leaf, string(consumeRef))
	}
}

func TestShouldRejectAppendGenesisKind_FR014(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("genesis", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("Append genesis succeeded, want reserved error")
	}
	if ref != "" {
		t.Fatalf("Append genesis ref = %q, want empty", string(ref))
	}
	if !strings.Contains(err.Error(), `"genesis"`) {
		t.Fatalf("Append genesis error = %v, want it to name genesis", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
	refs, err := db.AppendBatch([]CellInput{{Kind: "genesis", Payload: json.RawMessage(`{}`)}})
	if err == nil {
		t.Fatal("AppendBatch genesis succeeded, want reserved error")
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch genesis refs = %v, want none", refs)
	}
	if !strings.Contains(err.Error(), `"genesis"`) {
		t.Fatalf("AppendBatch genesis error = %v, want it to name genesis", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectAppendKvSetKind_FR014(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("kv.set", json.RawMessage(`{"key":"x","value":1}`))
	if err == nil {
		t.Fatal("Append kv.set succeeded, want reserved error")
	}
	if ref != "" {
		t.Fatalf("Append kv.set ref = %q, want empty", string(ref))
	}
	if !strings.Contains(err.Error(), `"kv.set"`) {
		t.Fatalf("Append kv.set error = %v, want it to name kv.set", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
	refs, err := db.AppendBatch([]CellInput{{Kind: "kv.set", Payload: json.RawMessage(`{"key":"x","value":1}`)}})
	if err == nil {
		t.Fatal("AppendBatch kv.set succeeded, want reserved error")
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch kv.set refs = %v, want none", refs)
	}
	if !strings.Contains(err.Error(), `"kv.set"`) {
		t.Fatalf("AppendBatch kv.set error = %v, want it to name kv.set", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectAppendKvDeleteKind_FR014(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("kv.delete", json.RawMessage(`{"key":"x"}`))
	if err == nil {
		t.Fatal("Append kv.delete succeeded, want reserved error")
	}
	if ref != "" {
		t.Fatalf("Append kv.delete ref = %q, want empty", string(ref))
	}
	if !strings.Contains(err.Error(), `"kv.delete"`) {
		t.Fatalf("Append kv.delete error = %v, want it to name kv.delete", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
	refs, err := db.AppendBatch([]CellInput{{Kind: "kv.delete", Payload: json.RawMessage(`{"key":"x"}`)}})
	if err == nil {
		t.Fatal("AppendBatch kv.delete succeeded, want reserved error")
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch kv.delete refs = %v, want none", refs)
	}
	if !strings.Contains(err.Error(), `"kv.delete"`) {
		t.Fatalf("AppendBatch kv.delete error = %v, want it to name kv.delete", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectAppendPositionKind_FR014(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("position", json.RawMessage(`{"leaf":"x"}`))
	if err == nil {
		t.Fatal("Append position succeeded, want reserved error")
	}
	if ref != "" {
		t.Fatalf("Append position ref = %q, want empty", string(ref))
	}
	if !strings.Contains(err.Error(), `"position"`) {
		t.Fatalf("Append position error = %v, want it to name position", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
	refs, err := db.AppendBatch([]CellInput{{Kind: "position", Payload: json.RawMessage(`{"leaf":"x"}`)}})
	if err == nil {
		t.Fatal("AppendBatch position succeeded, want reserved error")
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch position refs = %v, want none", refs)
	}
	if !strings.Contains(err.Error(), `"position"`) {
		t.Fatalf("AppendBatch position error = %v, want it to name position", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldRejectAppendConsumeKind_FR014(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	leafBefore := db.leaf
	orderBefore := len(db.order)
	ref, err := db.Append("consume", json.RawMessage(`{"ref":"x"}`))
	if err == nil {
		t.Fatal("Append consume succeeded, want reserved error")
	}
	if ref != "" {
		t.Fatalf("Append consume ref = %q, want empty", string(ref))
	}
	if !strings.Contains(err.Error(), `"consume"`) {
		t.Fatalf("Append consume error = %v, want it to name consume", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
	refs, err := db.AppendBatch([]CellInput{{Kind: "consume", Payload: json.RawMessage(`{"ref":"x"}`)}})
	if err == nil {
		t.Fatal("AppendBatch consume succeeded, want reserved error")
	}
	if len(refs) != 0 {
		t.Fatalf("AppendBatch consume refs = %v, want none", refs)
	}
	if !strings.Contains(err.Error(), `"consume"`) {
		t.Fatalf("AppendBatch consume error = %v, want it to name consume", err)
	}
	if db.leaf != leafBefore || len(db.order) != orderBefore {
		t.Fatalf("state changed leaf=%q order=%d, want %q/%d", db.leaf, len(db.order), leafBefore, orderBefore)
	}
}

func TestShouldSetDeleteAndRewindWhenReservedGateActive_FR014(t *testing.T) {
	db, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	setRef, err := db.Set("k", json.RawMessage(`"one"`))
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := db.Delete("k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	value, ok, err := db.Get("k", GetOptions{})
	if err != nil || ok {
		t.Fatalf("Get after Delete = %s, %v, %v, want absent", value, ok, err)
	}
	if err := db.Rewind(setRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	value, ok, err = db.Get("k", GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get after Rewind = %s, %v, %v, want one", value, ok, err)
	}
}

func TestShouldReturnConsumeRefWhenSealFailsAfterCommit_FR013_FR014(t *testing.T) {
	skipReadonlyDirectorySealTestOnWindows(t)
	storeDir := t.TempDir()
	db := openDurableDBForTest(t, storeDir, &Options{SealCells: 3})
	defer db.Close()
	activeDir := filepath.Join(storeDir, "active")
	t.Cleanup(func() { os.Chmod(activeDir, 0o700) })
	targetRef, err := db.Set("target", json.RawMessage(`1`))
	if err != nil {
		t.Fatalf("Set target: %v", err)
	}
	if err := os.Chmod(activeDir, 0o500); err != nil {
		t.Fatalf("chmod active dir: %v", err)
	}
	consumeRef, err := db.Consume(targetRef)
	if err == nil {
		t.Fatal("Consume with unwritable active dir succeeded, want seal error")
	}
	if consumeRef == "" {
		t.Fatalf("Consume ref on seal failure = empty, want committed ref with error %v", err)
	}
	consumeCell := db.byID[string(consumeRef)]
	if consumeCell == nil {
		t.Fatalf("consume cell %s missing after seal failure", consumeRef)
	}
	if consumeCell.Kind != "consume" {
		t.Fatalf("consume cell kind = %q, want consume", consumeCell.Kind)
	}
	if db.leaf != string(consumeRef) {
		t.Fatalf("leaf = %q, want consume ref %q", db.leaf, string(consumeRef))
	}
	if !db.consumed[string(targetRef)] {
		t.Fatalf("target %s not marked consumed after seal failure", targetRef)
	}
}
