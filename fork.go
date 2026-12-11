package dsess

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type forkPayload struct {
	LevelID   string           `json:"levelId"`
	FromRef   string           `json:"fromRef"`
	FromSeq   string           `json:"fromSeq"`
	Contracts []storedContract `json:"contracts"`
}

type forkHistoryRecord struct {
	seq       uint64
	contracts []storedContract
}

type forkContractSelection struct {
	stored  []storedContract
	runtime map[string]runtimeContract
}

// Fork seals the active segment, records a fork header in a new level, and sets the leaf to ref. Fork records the contracts effective at ref when contracts is empty and the canonical replacement set when contracts is non-empty. Fork returns an error for a closed DB, a pending seal failure, a missing ref, a replacement contract whose changed hash lacks a greater version, or a snapshot kind unavailable in the current contracts. A durable write failure after the fork manifest edit still applies the fork in this DB and returns the error. A sealing failure after the fork cell commits applies the fork and returns the error.
func (db *DB) Fork(ref Ref, contracts []Contract) error {
	if err := requireOpenDB(db); err != nil {
		return err
	}
	if db.sealErr != nil {
		return db.sealErr
	}
	targetCell, exists := db.byID[string(ref)]
	if !exists {
		return fmt.Errorf("%w: fork target %q does not exist", ErrInvalidInput, string(ref))
	}
	return executeFork(db, targetCell, contracts)
}

// ForkLeaf seals the active segment, records a fork header in a new level, and sets the leaf to the current leaf. ForkLeaf records the contracts effective at the current leaf when contracts is empty and the canonical replacement set when contracts is non-empty. ForkLeaf returns an error for a closed DB, a pending seal failure, a missing leaf, a replacement contract whose changed hash lacks a greater version, or a snapshot kind unavailable in the current contracts. A durable write failure after the fork manifest edit still applies the fork in this DB and returns the error. A sealing failure after the fork cell commits applies the fork and returns the error.
func (db *DB) ForkLeaf(contracts []Contract) error {
	if err := requireOpenDB(db); err != nil {
		return err
	}
	if db.sealErr != nil {
		return db.sealErr
	}
	targetCell, exists := db.byID[db.leaf]
	if !exists {
		return fmt.Errorf("%w: fork leaf %q does not exist", ErrInvalidInput, db.leaf)
	}
	return executeFork(db, targetCell, contracts)
}

func executeFork(db *DB, targetCell *Cell, declaredContracts []Contract) error {
	selection, err := resolveForkContractSelection(db, targetCell, declaredContracts)
	if err != nil {
		return err
	}
	if err := db.SealActiveSegment(); err != nil {
		return err
	}
	levelID, err := resolveForkLevelID(db)
	if err != nil {
		return err
	}
	if db.durable {
		forkEdit := manifestEdit{
			Type:      "fork",
			Segment:   db.activeSegment,
			LevelID:   levelID,
			FromRef:   targetCell.ID,
			FromSeq:   targetCell.Seq,
			Contracts: selection.stored,
		}
		if err := appendManifestEdit(db, forkEdit); err != nil {
			return err
		}
	}
	payload, err := json.Marshal(forkPayload{
		LevelID:   levelID,
		FromRef:   targetCell.ID,
		FromSeq:   targetCell.Seq,
		Contracts: selection.stored,
	})
	if err != nil {
		return fmt.Errorf("%w: marshal fork payload: %w", ErrMarshalFailed, err)
	}
	refs, appendErr := db.appendBatchInternal([]CellInput{{Kind: forkKind, Payload: payload}}, true)
	if len(refs) == 0 {
		if db.durable {
			applyForkContractSelection(db, targetCell, selection, db.nextSeq)
		}
		return appendErr
	}
	forkCell := db.byID[string(refs[0])]
	applyForkContractSelection(db, targetCell, selection, db.posByID[forkCell.ID])
	return appendErr
}

func applyForkContractSelection(db *DB, targetCell *Cell, selection forkContractSelection, forkSeq uint64) {
	db.leaf = targetCell.ID
	db.contracts = selection.runtime
	db.storedContracts = copyStoredContracts(selection.stored)
	db.recordForkContractSet(forkSeq, selection.stored)
	rebuildKVView(db)
}

func applyLatestForkEditLeaf(db *DB, latestForkEdit *manifestEdit, latestForkEditSeq uint64) {
	if latestForkEdit == nil || len(latestForkEdit.Contracts) == 0 {
		return
	}
	if db.nextSeq > latestForkEditSeq {
		return
	}
	for _, cellID := range db.order {
		cell := db.byID[cellID]
		if cell == nil || cell.Kind != forkKind {
			continue
		}
		var payload forkPayload
		if err := json.Unmarshal(cell.Payload, &payload); err == nil && payload.LevelID == latestForkEdit.LevelID {
			return
		}
	}
	if _, exists := db.byID[latestForkEdit.FromRef]; exists {
		db.leaf = latestForkEdit.FromRef
	}
}

func resolveForkContractSelection(db *DB, targetCell *Cell, declaredContracts []Contract) (forkContractSelection, error) {
	snapshotContracts := db.contractsEffectiveAtSeq(db.posByID[targetCell.ID])
	if len(declaredContracts) == 0 {
		runtimeContracts := make(map[string]runtimeContract, len(snapshotContracts))
		for _, snapshotEntry := range snapshotContracts {
			currentRuntime, exists := db.contracts[snapshotEntry.Name]
			if !exists || currentRuntime.stored.Hash != snapshotEntry.Hash {
				return forkContractSelection{}, fmt.Errorf("%w: fork snapshot kind %q is unavailable in the current contract set; supply replacement contracts", ErrInvalidInput, snapshotEntry.Name)
			}
			runtimeContracts[snapshotEntry.Name] = currentRuntime
		}
		return forkContractSelection{stored: snapshotContracts, runtime: runtimeContracts}, nil
	}
	canonicalSet, err := canonicalizeContracts(declaredContracts)
	if err != nil {
		return forkContractSelection{}, err
	}
	snapshotByName := make(map[string]storedContract, len(snapshotContracts))
	for _, snapshotEntry := range snapshotContracts {
		snapshotByName[snapshotEntry.Name] = snapshotEntry
	}
	for _, replacementEntry := range canonicalSet.stored {
		snapshotEntry, exists := snapshotByName[replacementEntry.Name]
		if !exists {
			continue
		}
		if replacementEntry.Hash != snapshotEntry.Hash && replacementEntry.Version <= snapshotEntry.Version {
			return forkContractSelection{}, fmt.Errorf("%w: kind %q hash changed but replacement version %d does not exceed snapshot version %d", ErrKindGenesisMismatch, replacementEntry.Name, replacementEntry.Version, snapshotEntry.Version)
		}
	}
	return forkContractSelection{stored: canonicalSet.stored, runtime: canonicalSet.runtime}, nil
}

func resolveForkLevelID(db *DB) (string, error) {
	if !db.durable {
		levelID, err := uuid.NewV7()
		if err != nil {
			return "", fmt.Errorf("%w: mint fork level id: %w", ErrStoreIO, err)
		}
		db.activeSegment = levelID.String() + ".jsonl"
		return levelID.String(), nil
	}
	if db.activeSegment == "" {
		segmentName, err := newLevelSegmentName()
		if err != nil {
			return "", err
		}
		db.activeSegment = segmentName
		if db.activeFile == nil {
			if err := openActiveFile(db); err != nil {
				return "", err
			}
		}
	}
	return strings.TrimSuffix(db.activeSegment, ".jsonl"), nil
}

func (db *DB) contractsEffectiveAtSeq(seq uint64) []storedContract {
	effectiveContracts := db.storedContracts
	for _, record := range db.forkHistory {
		if record.seq <= seq {
			effectiveContracts = record.contracts
		}
	}
	return copyStoredContracts(effectiveContracts)
}

func (db *DB) recordForkContractSet(seq uint64, contracts []storedContract) {
	for index := range db.forkHistory {
		if db.forkHistory[index].seq == seq {
			db.forkHistory[index].contracts = copyStoredContracts(contracts)
			return
		}
	}
	db.forkHistory = append(db.forkHistory, forkHistoryRecord{seq: seq, contracts: copyStoredContracts(contracts)})
}

func copyStoredContracts(contracts []storedContract) []storedContract {
	if contracts == nil {
		return nil
	}
	copiedContracts := make([]storedContract, len(contracts))
	copy(copiedContracts, contracts)
	return copiedContracts
}

func findStoredContractEntry(contracts []storedContract, kind string) (storedContract, bool) {
	for _, entry := range contracts {
		if entry.Name == kind {
			return entry, true
		}
	}
	return storedContract{}, false
}
