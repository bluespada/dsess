// Package dsess provides an append-only tree of immutable JSON cells.
// A DB stores cells in memory and identifies each cell by a Ref.
package dsess

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Ref identifies a cell stored in a DB.
type Ref string

// Cell is one immutable entry in a DB tree. Payload holds the raw JSON bytes exactly as stored. Deps holds refs that must resolve to existing cells at append time. Consumes holds refs settled by this cell.
type Cell struct {
	ID          string          `json:"id"`
	ParentID    string          `json:"parentId"`
	Seq         int64           `json:"seq"`
	Timestamp   time.Time       `json:"timestamp"`
	Kind        string          `json:"kind"`
	Payload     json.RawMessage `json:"payload"`
	Deps        []Ref           `json:"deps,omitempty"`
	Consumes    []Ref           `json:"consumes,omitempty"`
	ContentHash string          `json:"contentHash"`
}

const (
	genesisKind  = "genesis"
	kvSetKind    = "kv.set"
	kvDeleteKind = "kv.delete"
	positionKind = "position"
)

type genesisPayload struct {
	SealCells int   `json:"sealCells"`
	SealBytes int64 `json:"sealBytes"`
}

// ComputeCellHash returns the hex SHA-256 digest over the dsess-cell-v1 domain prefix, ID, ParentID, decimal Seq, Timestamp, Kind, comma-joined Deps and Consumes, and raw Payload bytes. ComputeCellHash returns an empty string for a nil cell.
func ComputeCellHash(cell *Cell) string {
	if cell == nil {
		return ""
	}
	hashState := sha256.New()
	// hash input: domain prefix, id, parentId, decimal seq, timestamp, kind, deps, consumes, raw payload bytes
	hashState.Write([]byte("dsess-cell-v1\x00"))
	hashState.Write([]byte(cell.ID))
	hashState.Write([]byte(cell.ParentID))
	hashState.Write([]byte(strconv.FormatInt(cell.Seq, 10)))
	hashState.Write([]byte(cell.Timestamp.Format(time.RFC3339Nano)))
	hashState.Write([]byte(cell.Kind))
	hashState.Write([]byte(joinRefStrings(cell.Deps)))
	hashState.Write([]byte(joinRefStrings(cell.Consumes)))
	hashState.Write(cell.Payload)
	return hex.EncodeToString(hashState.Sum(nil))
}

func joinRefStrings(refs []Ref) string {
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, string(ref))
	}
	return strings.Join(names, ",")
}

func generateCellID() (string, error) {
	var rawID [16]byte
	if _, err := rand.Read(rawID[:]); err != nil {
		return "", fmt.Errorf("mint cell id: %w", err)
	}
	return hex.EncodeToString(rawID[:]), nil
}

func copyPayloadBytes(payload json.RawMessage) json.RawMessage {
	if payload == nil {
		return nil
	}
	copiedPayload := make(json.RawMessage, len(payload))
	copy(copiedPayload, payload)
	return copiedPayload
}

func copyRefs(refs []Ref) []Ref {
	if refs == nil {
		return nil
	}
	copiedRefs := make([]Ref, len(refs))
	copy(copiedRefs, refs)
	return copiedRefs
}

func createGenesisCell(sealCells int, sealBytes int64) (*Cell, error) {
	cellID, err := generateCellID()
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(genesisPayload{SealCells: sealCells, SealBytes: sealBytes})
	if err != nil {
		return nil, fmt.Errorf("marshal genesis payload: %w", err)
	}
	genesisCell := &Cell{
		ID:        cellID,
		ParentID:  "",
		Seq:       0,
		Timestamp: time.Now().UTC(),
		Kind:      genesisKind,
		Payload:   payload,
	}
	genesisCell.ContentHash = ComputeCellHash(genesisCell)
	return genesisCell, nil
}
