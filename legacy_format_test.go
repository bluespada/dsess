package dsess

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type legacyFormat3CellForTest struct {
	ID          string          `json:"id"`
	ParentID    string          `json:"parentId"`
	Seq         int64           `json:"seq"`
	Timestamp   time.Time       `json:"timestamp"`
	Kind        string          `json:"kind"`
	Payload     json.RawMessage `json:"payload"`
	ContentHash string          `json:"contentHash"`
}

func buildLegacyFormat3GenesisLineForTest(t *testing.T) []byte {
	t.Helper()
	payload, err := json.Marshal(genesisPayload{Format: 3, SealCells: defaultSealCells, SealBytes: defaultSealBytes, MaxPayloadBytes: defaultMaxPayloadBytes, Contracts: mustCanonicalizeBuiltinSetForTest(t).stored})
	if err != nil {
		t.Fatalf("marshal legacy genesis payload: %v", err)
	}
	legacyCell := legacyFormat3CellForTest{
		ID:          "cccccccccccccccccccccccccccccccc",
		ParentID:    "",
		Seq:         0,
		Timestamp:   time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		Kind:        genesisKind,
		Payload:     payload,
		ContentHash: strings.Repeat("a", 64),
	}
	line, err := json.Marshal(legacyCell)
	if err != nil {
		t.Fatalf("marshal legacy genesis cell: %v", err)
	}
	return append(line, '\n')
}

func buildLegacyFormat3StoreForTest(t *testing.T, sealed bool) string {
	t.Helper()
	storeDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storeDir, "segments"), 0o755); err != nil {
		t.Fatalf("mkdir segments: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storeDir, "active"), 0o755); err != nil {
		t.Fatalf("mkdir active: %v", err)
	}
	if err := writeCurrentPointer(storeDir); err != nil {
		t.Fatalf("write CURRENT: %v", err)
	}
	genesisLine := buildLegacyFormat3GenesisLineForTest(t)
	commitLine, err := marshalCommitMarker([]string{"cccccccccccccccccccccccccccccccc"})
	if err != nil {
		t.Fatalf("marshal legacy commit marker: %v", err)
	}
	if !sealed {
		seedDB := createEmptyDB(true, storeDir, defaultSealCells, defaultSealBytes, defaultMaxPayloadBytes, false, mustCanonicalizeBuiltinSetForTest(t))
		if err := appendManifestEdit(seedDB, manifestEdit{Type: "snapshot"}); err != nil {
			t.Fatalf("append snapshot edit: %v", err)
		}
		if err := os.WriteFile(filepath.Join(storeDir, "active", "legacy-active.jsonl"), append(genesisLine, commitLine...), 0o600); err != nil {
			t.Fatalf("write legacy active segment: %v", err)
		}
		return storeDir
	}
	sealLine := []byte(fmt.Sprintf("{\"type\":\"seal\",\"segment\":\"legacy-segment.jsonl\",\"seqLo\":0,\"seqHi\":0,\"cells\":1,\"bytes\":%d,\"merkleRoot\":\"abc\",\"prevSeal\":\"\"}\n", len(genesisLine)))
	segmentName := "legacy-segment.jsonl"
	if err := os.WriteFile(filepath.Join(storeDir, "segments", segmentName), append(genesisLine, sealLine...), 0o600); err != nil {
		t.Fatalf("write legacy sealed segment: %v", err)
	}
	snapshotLine, err := json.Marshal(manifestEdit{Type: "snapshot"})
	if err != nil {
		t.Fatalf("marshal snapshot edit: %v", err)
	}
	manifestContent := append(append(snapshotLine, '\n'), sealLine...)
	if err := os.WriteFile(filepath.Join(storeDir, "MANIFEST-000001.jsonl"), manifestContent, 0o600); err != nil {
		t.Fatalf("write legacy manifest: %v", err)
	}
	return storeDir
}

func TestShouldRejectGenuineFormat3ActiveStore_FR005(t *testing.T) {
	storeDir := buildLegacyFormat3StoreForTest(t, false)
	if _, err := Open(storeDir, nil); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("Open genuine format 3 active store error = %v, want ErrKindGenesisMismatch", err)
	}
	if err := ValidateGenesisContracts(storeDir, nil); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("ValidateGenesisContracts genuine format 3 active store error = %v, want ErrKindGenesisMismatch", err)
	}
}

func TestShouldRejectGenuineFormat3SealedStore_FR005(t *testing.T) {
	storeDir := buildLegacyFormat3StoreForTest(t, true)
	if _, err := Open(storeDir, nil); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("Open genuine format 3 sealed store error = %v, want ErrKindGenesisMismatch", err)
	}
	if err := ValidateGenesisContracts(storeDir, nil); !errors.Is(err, ErrKindGenesisMismatch) {
		t.Fatalf("ValidateGenesisContracts genuine format 3 sealed store error = %v, want ErrKindGenesisMismatch", err)
	}
}
