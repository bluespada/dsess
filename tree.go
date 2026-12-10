package dsess

import (
	"encoding/json"
	"fmt"
	"slices"
)

type positionPayload struct {
	Leaf string `json:"leaf"`
}

// Rewind moves the leaf to ref and records the move as a position cell under the current leaf. Rewind returns an error when ref does not exist, the DB is closed, or a previous sealing failure is pending. Rewinding to the current leaf writes no cell.
func (db *DB) Rewind(ref Ref) error {
	if err := requireOpenDB(db); err != nil {
		return err
	}
	if db.sealErr != nil {
		return db.sealErr
	}
	targetCell, exists := db.byID[string(ref)]
	if !exists {
		return fmt.Errorf("%w: rewind target %q does not exist", ErrInvalidInput, string(ref))
	}
	if db.leaf == targetCell.ID {
		return nil
	}
	payload, err := json.Marshal(positionPayload{Leaf: targetCell.ID})
	if err != nil {
		return fmt.Errorf("%w: marshal position payload: %w", ErrMarshalFailed, err)
	}
	candidateCells, err := buildCandidateCells(db, []CellInput{{Kind: positionKind, Payload: payload}})
	if err != nil {
		return err
	}
	if err := validateCandidateBatch(db, candidateCells); err != nil {
		return err
	}
	if err := runKindVerifiers(db, candidateCells); err != nil {
		return err
	}
	_, committed, commitErr := commitAndIndexCells(db, candidateCells)
	if committed {
		db.leaf = targetCell.ID
		rebuildKVView(db)
	}
	return commitErr
}

func restoreLeafPosition(db *DB) {
	for _, cellID := range db.order {
		cell := db.byID[cellID]
		if cell == nil {
			continue
		}
		if cell.Kind == positionKind {
			var payload positionPayload
			if err := json.Unmarshal(cell.Payload, &payload); err == nil {
				if _, exists := db.byID[payload.Leaf]; exists {
					db.leaf = payload.Leaf
					continue
				}
			}
		}
		if cell.Kind == forkKind {
			var payload forkPayload
			if err := json.Unmarshal(cell.Payload, &payload); err == nil {
				if _, exists := db.byID[payload.FromRef]; exists {
					db.leaf = payload.FromRef
					continue
				}
			}
		}
		db.leaf = cell.ID
	}
}

func collectLeafPathCells(db *DB) []*Cell {
	var pathCells []*Cell
	for currentID := db.leaf; currentID != ""; {
		cell, exists := db.byID[currentID]
		if !exists {
			break
		}
		pathCells = append(pathCells, cell)
		currentID = cell.ParentID
	}
	slices.Reverse(pathCells)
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
