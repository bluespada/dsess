// Package dsess provides an append-only tree of immutable JSON cells.
// A DB stores cells in memory and identifies each cell by a Ref.
package dsess

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"lukechampine.com/blake3"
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
	consumeKind  = "consume"
	forkKind     = "fork"
)

const (
	cellHashContext = "github.com/bluespada/dsess 2026-12-10 cell content hash v2"
	genesisFormat   = 3
)

type genesisPayload struct {
	Format          int              `json:"format"`
	SealCells       int              `json:"sealCells"`
	SealBytes       int64            `json:"sealBytes"`
	MaxPayloadBytes int64            `json:"maxPayloadBytes"`
	Contracts       []storedContract `json:"contracts,omitempty"`
}

// ComputeCellHash returns the 32-byte hex BLAKE3 derive-key digest over length-prefixed ID, ParentID, decimal Seq, RFC3339Nano Timestamp, Kind, counted Deps, counted Consumes, and raw Payload fields. ComputeCellHash returns an empty string for a nil cell.
func ComputeCellHash(cell *Cell) string {
	if cell == nil {
		return ""
	}
	hashInput := make([]byte, 0, 64+len(cell.Payload))
	// hash input: 8-byte big-endian length prefix per field, 8-byte big-endian count before each ref list
	hashInput = writeLengthPrefixedField(hashInput, []byte(cell.ID))
	hashInput = writeLengthPrefixedField(hashInput, []byte(cell.ParentID))
	hashInput = writeLengthPrefixedField(hashInput, []byte(strconv.FormatInt(cell.Seq, 10)))
	hashInput = writeLengthPrefixedField(hashInput, []byte(cell.Timestamp.Format(time.RFC3339Nano)))
	hashInput = writeLengthPrefixedField(hashInput, []byte(cell.Kind))
	hashInput = writeRefCount(hashInput, len(cell.Deps))
	for _, ref := range cell.Deps {
		hashInput = writeLengthPrefixedField(hashInput, []byte(string(ref)))
	}
	hashInput = writeRefCount(hashInput, len(cell.Consumes))
	for _, ref := range cell.Consumes {
		hashInput = writeLengthPrefixedField(hashInput, []byte(string(ref)))
	}
	hashInput = writeLengthPrefixedField(hashInput, cell.Payload)
	var digest [32]byte
	blake3.DeriveKey(digest[:], cellHashContext, hashInput)
	return hex.EncodeToString(digest[:])
}

func writeLengthPrefixedField(input []byte, field []byte) []byte {
	var lengthBytes [8]byte
	binary.BigEndian.PutUint64(lengthBytes[:], uint64(len(field)))
	input = append(input, lengthBytes[:]...)
	return append(input, field...)
}

func writeRefCount(input []byte, count int) []byte {
	var countBytes [8]byte
	binary.BigEndian.PutUint64(countBytes[:], uint64(count))
	return append(input, countBytes[:]...)
}

func generateCellID() (string, error) {
	var rawID [16]byte
	if _, err := rand.Read(rawID[:]); err != nil {
		return "", fmt.Errorf("%w: mint cell id: %w", ErrMintCellID, err)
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

func createGenesisCell(sealCells int, sealBytes int64, maxPayloadBytes int64, contracts []storedContract) (*Cell, error) {
	cellID, err := generateCellID()
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(genesisPayload{Format: genesisFormat, SealCells: sealCells, SealBytes: sealBytes, MaxPayloadBytes: maxPayloadBytes, Contracts: contracts})
	if err != nil {
		return nil, fmt.Errorf("%w: marshal genesis payload: %w", ErrMarshalFailed, err)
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
