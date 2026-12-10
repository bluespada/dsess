package dsess

import (
	"encoding/json"
	"fmt"
	"time"
)

type positionPayload struct {
	Leaf string `json:"leaf"`
}

// Rewind moves the leaf to ref and records the move as a position cell under the current leaf. Rewind returns an error when ref does not exist or the DB is closed. Rewinding to the current leaf writes no cell.
func (db *DB) Rewind(ref Ref) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := requireOpenDB(db); err != nil {
		return err
	}
	if db.sealErr != nil {
		return db.sealErr
	}
	targetCell, exists := db.byID[string(ref)]
	if !exists {
		return fmt.Errorf("rewind target %q does not exist", string(ref))
	}
	if db.leaf == targetCell.ID {
		return nil
	}
	payload, err := json.Marshal(positionPayload{Leaf: targetCell.ID})
	if err != nil {
		return fmt.Errorf("marshal position payload: %w", err)
	}
	cellID, err := mintUniqueCellID(db, map[string]bool{})
	if err != nil {
		return err
	}
	positionCell := &Cell{
		ID:        cellID,
		ParentID:  db.leaf,
		Seq:       db.nextSeq,
		Timestamp: time.Now().UTC(),
		Kind:      positionKind,
		Payload:   payload,
	}
	positionCell.ContentHash = ComputeCellHash(positionCell)
	candidateCells := []*Cell{positionCell}
	if err := validateCandidateBatch(db, candidateCells); err != nil {
		return err
	}
	_, commitErr := commitAndIndexCells(db, candidateCells)
	db.leaf = targetCell.ID
	rebuildKVView(db)
	return commitErr
}

func restoreLeafPosition(db *DB) {
	for index := len(db.order) - 1; index >= 0; index-- {
		cell := db.byID[db.order[index]]
		if cell == nil || cell.Kind != positionKind {
			continue
		}
		var payload positionPayload
		if err := json.Unmarshal(cell.Payload, &payload); err != nil {
			continue
		}
		if _, exists := db.byID[payload.Leaf]; exists {
			db.leaf = payload.Leaf
			return
		}
	}
}

func leafPathCells(db *DB) []*Cell {
	var reversedCells []*Cell
	for currentID := db.leaf; currentID != ""; {
		cell, exists := db.byID[currentID]
		if !exists {
			break
		}
		reversedCells = append(reversedCells, cell)
		currentID = cell.ParentID
	}
	pathCells := make([]*Cell, 0, len(reversedCells))
	for index := len(reversedCells) - 1; index >= 0; index-- {
		pathCells = append(pathCells, reversedCells[index])
	}
	return pathCells
}

func cloneCell(cell *Cell) *Cell {
	if cell == nil {
		return nil
	}
	clonedCell := *cell
	clonedCell.Payload = copyPayloadBytes(cell.Payload)
	clonedCell.Deps = copyRefs(cell.Deps)
	clonedCell.Consumes = copyRefs(cell.Consumes)
	return &clonedCell
}
