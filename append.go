package dsess

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"time"
)

// CellInput carries the caller-supplied fields of one appended cell. Kind names a registered kind on the DB.
type CellInput struct {
	Kind     string
	Payload  json.RawMessage
	Deps     []Ref
	Consumes []Ref
}

// Append appends one cell of kind with payload as a child of the current leaf and returns its ref. The leaf advances to the new cell. Append returns an error for a reserved kind, an unregistered kind, a verifier rejection, a closed DB, or a sealing failure after a durable commit. A sealing failure returns an empty ref although the cell stays committed.
func (db *DB) Append(kind string, payload json.RawMessage) (Ref, error) {
	refs, err := db.AppendBatch([]CellInput{{Kind: kind, Payload: payload}})
	if err != nil {
		return "", err
	}
	return refs[0], nil
}

// AppendBatch appends inputs as a consecutive chain under the current leaf and returns the new refs in input order. The leaf advances to the last appended cell. AppendBatch returns an error and indexes no cell for an empty batch, a reserved kind, an unregistered kind, an unresolved dep, a dep duplicated anywhere in the batch, an already consumed consumes ref, a verifier rejection, a closed DB, or a durable write failure. A sealing failure after a durable commit returns the refs with a non-nil error.
func (db *DB) AppendBatch(inputs []CellInput) ([]Ref, error) {
	return db.appendBatchInternal(inputs, false)
}

func (db *DB) appendBatchInternal(inputs []CellInput, allowReservedKinds bool) ([]Ref, error) {
	if err := requireOpenDB(db); err != nil {
		return nil, err
	}
	if db.sealErr != nil {
		return nil, db.sealErr
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("%w: append batch must contain at least one cell", ErrInvalidInput)
	}
	if !allowReservedKinds {
		for _, input := range inputs {
			if isReservedKind(input.Kind) {
				return nil, fmt.Errorf("%w: kind %q is reserved", ErrInvalidInput, input.Kind)
			}
		}
	}
	candidateCells, err := buildCandidateCells(db, inputs)
	if err != nil {
		return nil, err
	}
	if err := validateCandidateBatch(db, candidateCells); err != nil {
		return nil, err
	}
	if err := runKindVerifiers(db, candidateCells); err != nil {
		return nil, err
	}
	refs, _, err := commitAndIndexCells(db, candidateCells)
	return refs, err
}

func (db *DB) appendOneInternal(kind string, payload json.RawMessage) (Ref, error) {
	refs, err := db.appendBatchInternal([]CellInput{{Kind: kind, Payload: payload}}, true)
	if err != nil {
		return "", err
	}
	return refs[0], nil
}

func isReservedKind(kind string) bool {
	switch kind {
	case genesisKind, kvSetKind, kvDeleteKind, positionKind, consumeKind, forkKind:
		return true
	}
	return false
}

func buildCandidateCells(db *DB, inputs []CellInput) ([]*Cell, error) {
	candidateCells := make([]*Cell, 0, len(inputs))
	stagedIDs := make(map[string]bool, len(inputs))
	parentID := db.leaf
	prevHash := db.tipHash
	for index, input := range inputs {
		cellID, err := generateUniqueCellID(db, stagedIDs)
		if err != nil {
			return nil, err
		}
		payload := copyPayloadBytes(input.Payload)
		if len(payload) == 0 {
			payload = json.RawMessage("null")
		}
		candidateCell := &Cell{
			ID:        cellID,
			ParentID:  parentID,
			Timestamp: time.Now().UTC(),
			Kind:      input.Kind,
			Payload:   payload,
			Deps:      copyRefs(input.Deps),
			Consumes:  copyRefs(input.Consumes),
		}
		prevHash = assignCellSequence(candidateCell, db.disableHash, db.nextSeq+uint64(index), prevHash)
		candidateCells = append(candidateCells, candidateCell)
		stagedIDs[cellID] = true
		parentID = cellID
	}
	return candidateCells, nil
}

func runKindVerifiers(db *DB, candidateCells []*Cell) error {
	for _, candidateCell := range candidateCells {
		runtimeContract := db.contracts[candidateCell.Kind]
		if runtimeContract.verify == nil {
			continue
		}
		if err := runtimeContract.verify(cloneCell(candidateCell)); err != nil {
			return fmt.Errorf("%w: verify kind %q: %w", ErrVerifierRejected, candidateCell.Kind, err)
		}
	}
	return nil
}

func commitAndIndexCells(db *DB, candidateCells []*Cell) ([]Ref, bool, error) {
	writtenBytes, err := commitCandidateCells(db, candidateCells)
	if err != nil {
		return nil, false, err
	}
	refs := make([]Ref, 0, len(candidateCells))
	startPosition := db.nextSeq
	for index, candidateCell := range candidateCells {
		indexCellAndAdvanceLeaf(db, candidateCell, startPosition+uint64(index))
		applyKVCellToView(db, candidateCell)
		refs = append(refs, Ref(candidateCell.ID))
	}
	db.activeBytes += writtenBytes
	if err := sealActiveSegmentIfNeeded(db); err != nil {
		db.sealErr = err
		return refs, true, err
	}
	return refs, true, nil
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
		return 0, fmt.Errorf("%w: seek active segment: %w", ErrStoreIO, err)
	}
	// fsync order: batch lines and marker reach disk before indexing or acknowledgement
	db.dirtyActive = true
	if _, err := db.activeFile.Write(batchBuffer.Bytes()); err != nil {
		rollbackActiveSegment(db, startOffset)
		return 0, fmt.Errorf("%w: write active segment: %w", ErrStoreIO, err)
	}
	if err := db.activeFile.Sync(); err != nil {
		rollbackActiveSegment(db, startOffset)
		return 0, fmt.Errorf("%w: sync active segment: %w", ErrStoreIO, err)
	}
	db.dirtyActive = false
	return writtenBytes, nil
}

func rollbackActiveSegment(db *DB, startOffset int64) {
	if err := db.activeFile.Truncate(startOffset); err != nil {
		return
	}
	if _, err := db.activeFile.Seek(startOffset, io.SeekStart); err != nil {
		return
	}
	if err := db.activeFile.Sync(); err == nil {
		db.dirtyActive = false
	}
}

func sealActiveSegmentIfNeeded(db *DB) error {
	activeCells := db.nextSeq - db.activeStartSeq
	if activeCells < uint64(db.sealCells) && db.activeBytes < db.sealBytes {
		return nil
	}
	return sealActiveSegmentLocked(db)
}

func generateUniqueCellID(db *DB, stagedIDs map[string]bool) (string, error) {
	for {
		cellID, err := generateCellID()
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
	if db.disableHash {
		if len(candidateCells) > 0 && db.nextSeq+uint64(len(candidateCells)-1) > uint64(math.MaxInt64) {
			return fmt.Errorf("%w: numeric sequence exhausted at position %d", ErrInvalidInput, db.nextSeq)
		}
	}
	stagedConsumes := make(map[string]bool)
	stagedDeps := make(map[string]bool)
	stagedIDs := make(map[string]bool, len(candidateCells))
	for _, candidateCell := range candidateCells {
		runtimeContract, registered := db.contracts[candidateCell.Kind]
		if !registered {
			return fmt.Errorf("%w: kind %q is not registered", ErrKindNotRegistered, candidateCell.Kind)
		}
		if !json.Valid(candidateCell.Payload) {
			return fmt.Errorf("%w: kind %q payload is not valid JSON", ErrInvalidInput, candidateCell.Kind)
		}
		if bytes.ContainsAny(candidateCell.Payload, "\r\n") {
			return fmt.Errorf("%w: kind %q payload contains a line break", ErrInvalidInput, candidateCell.Kind)
		}
		if int64(len(candidateCell.Payload)) > db.maxPayloadBytes {
			return fmt.Errorf("%w: kind %q payload exceeds payload limit %d bytes", ErrInvalidInput, candidateCell.Kind, db.maxPayloadBytes)
		}
		if err := validatePayloadAgainstContract(runtimeContract, candidateCell.Payload); err != nil {
			return err
		}
		for _, depRef := range candidateCell.Deps {
			depID := string(depRef)
			if stagedDeps[depID] {
				return fmt.Errorf("%w: dep %q is duplicated in the batch", ErrInvalidInput, depID)
			}
			stagedDeps[depID] = true
			if !lookupCellInCandidateBatch(db, depID, stagedIDs) {
				return fmt.Errorf("%w: dep %q does not resolve to an existing cell", ErrInvalidInput, depID)
			}
		}
		for _, consumedRef := range candidateCell.Consumes {
			consumedID := string(consumedRef)
			if !lookupCellInCandidateBatch(db, consumedID, stagedIDs) {
				return fmt.Errorf("%w: consumes ref %q does not resolve to an existing cell", ErrInvalidInput, consumedID)
			}
			if db.consumed[consumedID] || stagedConsumes[consumedID] {
				return fmt.Errorf("%w: ref %q is already consumed", ErrAlreadyConsumed, consumedID)
			}
			stagedConsumes[consumedID] = true
		}
		stagedIDs[candidateCell.ID] = true
	}
	return nil
}

func lookupCellInCandidateBatch(db *DB, cellID string, stagedIDs map[string]bool) bool {
	if stagedIDs[cellID] {
		return true
	}
	_, exists := db.byID[cellID]
	return exists
}

func indexCellAndAdvanceLeaf(db *DB, cell *Cell, position uint64) {
	if db.byID == nil {
		db.byID = make(map[string]*Cell)
	}
	if db.posByID == nil {
		db.posByID = make(map[string]uint64)
	}
	if db.consumed == nil {
		db.consumed = make(map[string]bool)
	}
	db.byID[cell.ID] = cell
	db.posByID[cell.ID] = position
	db.tipHash = cell.Seq
	db.order = append(db.order, cell.ID)
	for _, consumedRef := range cell.Consumes {
		db.consumed[string(consumedRef)] = true
	}
	db.leaf = cell.ID
	db.nextSeq = position + 1
}
