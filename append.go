package dsess

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// CellInput carries the caller-supplied fields of one appended cell. Kind names a registered kind on the DB.
type CellInput struct {
	Kind     string
	Payload  json.RawMessage
	Deps     []Ref
	Consumes []Ref
}

// Append appends one cell of kind with payload as a child of the current leaf and returns its ref. The leaf advances to the new cell. Append returns an error for an unregistered kind, a verifier rejection, a closed DB, or a sealing failure after a durable commit.
func (db *DB) Append(kind string, payload json.RawMessage) (Ref, error) {
	refs, err := db.AppendBatch([]CellInput{{Kind: kind, Payload: payload}})
	if err != nil {
		return "", err
	}
	return refs[0], nil
}

// AppendBatch appends inputs as a consecutive chain under the current leaf and returns the new refs in input order. The leaf advances to the last appended cell. AppendBatch returns an error and indexes no cell for an unregistered kind, an unresolved dep, an already consumed consumes ref, a verifier rejection, a closed DB, or a durable write failure. A sealing failure after a durable commit returns the refs with a non-nil error.
func (db *DB) AppendBatch(inputs []CellInput) ([]Ref, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := requireOpenDB(db); err != nil {
		return nil, err
	}
	if db.sealErr != nil {
		return nil, db.sealErr
	}
	if len(inputs) == 0 {
		return nil, errors.New("append batch must contain at least one cell")
	}
	candidateCells := make([]*Cell, 0, len(inputs))
	stagedIDs := make(map[string]bool, len(inputs))
	parentID := db.leaf
	for index, input := range inputs {
		cellID, err := mintUniqueCellID(db, stagedIDs)
		if err != nil {
			return nil, err
		}
		candidateCell := &Cell{
			ID:        cellID,
			ParentID:  parentID,
			Seq:       db.nextSeq + int64(index),
			Timestamp: time.Now().UTC(),
			Kind:      input.Kind,
			Payload:   copyPayloadBytes(input.Payload),
			Deps:      copyRefs(input.Deps),
			Consumes:  copyRefs(input.Consumes),
		}
		candidateCell.ContentHash = ComputeCellHash(candidateCell)
		candidateCells = append(candidateCells, candidateCell)
		stagedIDs[cellID] = true
		parentID = cellID
	}
	if err := validateCandidateBatch(db, candidateCells); err != nil {
		return nil, err
	}
	for _, candidateCell := range candidateCells {
		verifyFunc := db.kinds[candidateCell.Kind]
		if verifyFunc == nil {
			continue
		}
		if err := verifyFunc(candidateCell); err != nil {
			return nil, fmt.Errorf("verify kind %q: %w", candidateCell.Kind, err)
		}
	}
	return commitAndIndexCells(db, candidateCells)
}

func commitAndIndexCells(db *DB, candidateCells []*Cell) ([]Ref, error) {
	writtenBytes, err := commitCandidateCells(db, candidateCells)
	if err != nil {
		return nil, err
	}
	refs := make([]Ref, 0, len(candidateCells))
	for _, candidateCell := range candidateCells {
		indexCell(db, candidateCell)
		for _, consumedRef := range candidateCell.Consumes {
			db.consumed[string(consumedRef)] = true
		}
		applyKVCellToView(db, candidateCell)
		refs = append(refs, Ref(candidateCell.ID))
	}
	db.activeBytes += writtenBytes
	if err := sealActiveSegmentIfNeeded(db); err != nil {
		db.sealErr = err
		return refs, err
	}
	return refs, nil
}

func commitCandidateCells(db *DB, candidateCells []*Cell) (int64, error) {
	var batchBuffer bytes.Buffer
	ids := make([]string, 0, len(candidateCells))
	for _, candidateCell := range candidateCells {
		line, err := marshalCellLineBytes(candidateCell)
		if err != nil {
			return 0, err
		}
		batchBuffer.Write(line)
		ids = append(ids, candidateCell.ID)
	}
	markerLine, err := marshalCommitMarker(ids)
	if err != nil {
		return 0, err
	}
	batchBuffer.Write(markerLine)
	writtenBytes := int64(batchBuffer.Len())
	if !db.durable {
		return writtenBytes, nil
	}
	startOffset, err := db.activeFile.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, fmt.Errorf("seek active segment: %w", err)
	}
	// fsync order: batch lines and marker reach disk before indexing or acknowledgement
	if _, err := db.activeFile.Write(batchBuffer.Bytes()); err != nil {
		rollbackActiveSegment(db, startOffset)
		return 0, fmt.Errorf("write active segment: %w", err)
	}
	if err := db.activeFile.Sync(); err != nil {
		rollbackActiveSegment(db, startOffset)
		return 0, fmt.Errorf("sync active segment: %w", err)
	}
	return writtenBytes, nil
}

func rollbackActiveSegment(db *DB, startOffset int64) {
	if err := db.activeFile.Truncate(startOffset); err != nil {
		return
	}
	if _, err := db.activeFile.Seek(startOffset, io.SeekStart); err != nil {
		return
	}
	db.activeFile.Sync()
}

func sealActiveSegmentIfNeeded(db *DB) error {
	activeCells := db.nextSeq - db.activeStartSeq
	if activeCells < int64(db.sealCells) && db.activeBytes < db.sealBytes {
		return nil
	}
	return sealActiveSegment(db)
}

func mintUniqueCellID(db *DB, stagedIDs map[string]bool) (string, error) {
	for {
		cellID, err := mintCellID()
		if err != nil {
			return "", err
		}
		if _, exists := db.byID[cellID]; exists {
			continue
		}
		if stagedIDs[cellID] {
			continue
		}
		return cellID, nil
	}
}

func validateCandidateBatch(db *DB, candidateCells []*Cell) error {
	stagedConsumes := make(map[string]bool)
	stagedIDs := make(map[string]bool, len(candidateCells))
	for _, candidateCell := range candidateCells {
		if _, registered := db.kinds[candidateCell.Kind]; !registered {
			return fmt.Errorf("kind %q is not registered", candidateCell.Kind)
		}
		if len(candidateCell.Payload) == 0 {
			candidateCell.Payload = json.RawMessage("null")
			candidateCell.ContentHash = ComputeCellHash(candidateCell)
		}
		if !json.Valid(candidateCell.Payload) {
			return fmt.Errorf("kind %q payload is not valid JSON", candidateCell.Kind)
		}
		if bytes.ContainsAny(candidateCell.Payload, "\r\n") {
			return fmt.Errorf("kind %q payload contains a line break", candidateCell.Kind)
		}
		for _, depRef := range candidateCell.Deps {
			if !cellExistsForBatch(db, string(depRef), stagedIDs) {
				return fmt.Errorf("dep %q does not resolve to an existing cell", string(depRef))
			}
		}
		for _, consumedRef := range candidateCell.Consumes {
			consumedID := string(consumedRef)
			if !cellExistsForBatch(db, consumedID, stagedIDs) {
				return fmt.Errorf("consumes ref %q does not resolve to an existing cell", consumedID)
			}
			if db.consumed[consumedID] || stagedConsumes[consumedID] {
				return fmt.Errorf("ref %q is already consumed", consumedID)
			}
			stagedConsumes[consumedID] = true
		}
		stagedIDs[candidateCell.ID] = true
	}
	return nil
}

func cellExistsForBatch(db *DB, cellID string, stagedIDs map[string]bool) bool {
	if stagedIDs[cellID] {
		return true
	}
	_, exists := db.byID[cellID]
	return exists
}

func indexCell(db *DB, cell *Cell) {
	db.byID[cell.ID] = cell
	db.order = append(db.order, cell.ID)
	if cell.ParentID != "" {
		db.children[cell.ParentID] = append(db.children[cell.ParentID], cell.ID)
	}
	db.leaf = cell.ID
	db.nextSeq = cell.Seq + 1
}
