package dsess

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// ValidateGenesisContracts compares supplied contracts against the contracts effective for the current level stored in dir and returns an error wrapping ErrKindGenesisMismatch on mismatch. ValidateGenesisContracts returns nil for a fresh path with no CURRENT pointer and no sealed segments and creates no files. ValidateGenesisContracts takes no writer lock and modifies no store file.
func ValidateGenesisContracts(dir string, contracts []Contract) error {
	if dir == "" {
		return fmt.Errorf("%w: dir must not be empty", ErrInvalidInput)
	}
	contractSet, err := canonicalizeContracts(contracts)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "CURRENT.json")); errors.Is(err, os.ErrNotExist) {
		return validateFreshStorePath(dir)
	} else if err != nil {
		return fmt.Errorf("%w: stat CURRENT: %w", ErrStoreIO, err)
	}
	genesis, err := readGenesisPayload(dir)
	if err != nil {
		return err
	}
	effectiveContracts, err := readEffectiveContracts(dir, genesis.Contracts)
	if err != nil {
		return err
	}
	return compareGenesisContracts(effectiveContracts, contractSet.stored)
}

func readEffectiveContracts(dir string, genesisContracts []storedContract) ([]storedContract, error) {
	forkContracts, hasForkContracts, err := readLatestForkContracts(dir)
	if err != nil {
		return nil, err
	}
	if hasForkContracts {
		return forkContracts, nil
	}
	return genesisContracts, nil
}

func readLatestForkContracts(dir string) ([]storedContract, bool, error) {
	pointerBytes, err := os.ReadFile(filepath.Join(dir, "CURRENT.json"))
	if err != nil {
		return nil, false, fmt.Errorf("%w: read CURRENT: %w", ErrStoreIO, err)
	}
	var pointer currentPointer
	if err := json.Unmarshal(pointerBytes, &pointer); err != nil {
		return nil, false, fmt.Errorf("%w: parse CURRENT: %w", ErrCorruptStore, err)
	}
	manifestName := filepath.Base(pointer.Manifest)
	if manifestName == "." {
		return nil, false, fmt.Errorf("%w: CURRENT names no manifest", ErrCorruptStore)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return nil, false, fmt.Errorf("%w: read MANIFEST: %w", ErrStoreIO, err)
	}
	edits, _, err := parseManifestEdits(manifestBytes)
	if err != nil {
		return nil, false, err
	}
	for editIndex := len(edits) - 1; editIndex >= 0; editIndex-- {
		if edits[editIndex].Type == "fork" && len(edits[editIndex].Contracts) > 0 {
			return edits[editIndex].Contracts, true, nil
		}
	}
	return nil, false, nil
}

func validateFreshStorePath(dir string) error {
	segmentEntries, segmentErr := os.ReadDir(filepath.Join(dir, "segments"))
	if segmentErr != nil && !errors.Is(segmentErr, os.ErrNotExist) {
		return fmt.Errorf("%w: read segments directory: %w", ErrStoreIO, segmentErr)
	}
	for _, segmentEntry := range segmentEntries {
		if filepath.Ext(segmentEntry.Name()) == ".jsonl" {
			return fmt.Errorf("%w: CURRENT is missing but sealed segments exist in %s", ErrCorruptStore, dir)
		}
	}
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "MANIFEST-000001.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: read MANIFEST: %w", ErrStoreIO, err)
	}
	edits, _, err := parseManifestEdits(manifestBytes)
	if err != nil {
		return err
	}
	for _, edit := range edits {
		if edit.Type == "seal" {
			return fmt.Errorf("%w: CURRENT is missing but sealed segments exist in %s", ErrCorruptStore, dir)
		}
	}
	return nil
}

func compareGenesisContracts(stored []storedContract, supplied []storedContract) error {
	storedByName := make(map[string]storedContract, len(stored))
	for _, storedEntry := range stored {
		storedByName[storedEntry.Name] = storedEntry
	}
	suppliedByName := make(map[string]storedContract, len(supplied))
	for _, suppliedEntry := range supplied {
		suppliedByName[suppliedEntry.Name] = suppliedEntry
	}
	kindNames := make([]string, 0, len(storedByName)+len(suppliedByName))
	for kindName := range storedByName {
		kindNames = append(kindNames, kindName)
	}
	for kindName := range suppliedByName {
		if _, exists := storedByName[kindName]; !exists {
			kindNames = append(kindNames, kindName)
		}
	}
	sort.Strings(kindNames)
	for _, kindName := range kindNames {
		storedEntry, inStored := storedByName[kindName]
		suppliedEntry, inSupplied := suppliedByName[kindName]
		if !inStored {
			return fmt.Errorf("%w: kind %q is missing in store genesis contracts", ErrKindGenesisMismatch, kindName)
		}
		if !inSupplied {
			return fmt.Errorf("%w: kind %q is extra in store genesis contracts", ErrKindGenesisMismatch, kindName)
		}
		if storedEntry.Version != suppliedEntry.Version {
			return fmt.Errorf("%w: kind %q version mismatch: stored version %d, supplied version %d", ErrKindGenesisMismatch, kindName, storedEntry.Version, suppliedEntry.Version)
		}
		if storedEntry.Hash != suppliedEntry.Hash || !matchesStoredFields(storedEntry.Fields, suppliedEntry.Fields) {
			return fmt.Errorf("%w: kind %q hash mismatch: stored hash %q, supplied hash %q (stored fields %+v, supplied fields %+v)", ErrKindGenesisMismatch, kindName, storedEntry.Hash, suppliedEntry.Hash, storedEntry.Fields, suppliedEntry.Fields)
		}
	}
	if len(stored) != len(supplied) {
		return fmt.Errorf("%w: genesis contract count mismatch: stored %d, supplied %d", ErrKindGenesisMismatch, len(stored), len(supplied))
	}
	return nil
}

func matchesStoredFields(left []storedField, right []storedField) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func readGenesisPayload(dir string) (genesisPayload, error) {
	payload, _, err := readGenesisState(dir)
	return payload, err
}

func readGenesisState(dir string) (genesisPayload, []manifestEdit, error) {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		payload, edits, retryable, err := readGenesisPayloadOnce(dir)
		if err == nil {
			return payload, edits, nil
		}
		lastErr = err
		if !retryable {
			break
		}
		runtime.Gosched()
	}
	return genesisPayload{}, nil, lastErr
}

func readGenesisPayloadOnce(dir string) (genesisPayload, []manifestEdit, bool, error) {
	pointerBytes, err := os.ReadFile(filepath.Join(dir, "CURRENT.json"))
	if err != nil {
		return genesisPayload{}, nil, false, fmt.Errorf("%w: read CURRENT: %w", ErrStoreIO, err)
	}
	var pointer currentPointer
	if err := json.Unmarshal(pointerBytes, &pointer); err != nil {
		return genesisPayload{}, nil, false, fmt.Errorf("%w: parse CURRENT: %w", ErrCorruptStore, err)
	}
	manifestName := filepath.Base(pointer.Manifest)
	if manifestName == "." {
		return genesisPayload{}, nil, false, fmt.Errorf("%w: CURRENT names no manifest", ErrCorruptStore)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return genesisPayload{}, nil, false, fmt.Errorf("%w: read MANIFEST: %w", ErrStoreIO, err)
	}
	edits, _, err := parseManifestEdits(manifestBytes)
	if err != nil {
		return genesisPayload{}, nil, false, err
	}
	var firstSealEdit *manifestEdit
	for index := range edits {
		if edits[index].Type == "seal" {
			firstSealEdit = &edits[index]
			break
		}
	}
	if firstSealEdit != nil {
		genesisCell, err := readGenesisCellFromSealedSegment(dir, firstSealEdit.Segment)
		if err != nil {
			return genesisPayload{}, nil, false, err
		}
		if firstSealEdit.SeqLo != genesisCell.Seq {
			return genesisPayload{}, nil, false, fmt.Errorf("%w: first sealed segment %s starts at seq %q, want genesis seq %q", ErrCorruptStore, firstSealEdit.Segment, firstSealEdit.SeqLo, genesisCell.Seq)
		}
		payload, err := extractGenesisPayload(genesisCell)
		return payload, edits, false, err
	}
	genesisCell, err := readGenesisCellFromActiveSegment(dir)
	if err != nil {
		return genesisPayload{}, edits, true, err
	}
	payload, err := extractGenesisPayload(genesisCell)
	return payload, edits, false, err
}

func readGenesisCellFromSealedSegment(dir string, segmentName string) (*Cell, error) {
	segmentFile, err := os.Open(filepath.Join(dir, "segments", filepath.Base(segmentName)))
	if err != nil {
		return nil, fmt.Errorf("%w: read sealed segment %s: %w", ErrStoreIO, segmentName, err)
	}
	defer segmentFile.Close()
	reader := bufio.NewReaderSize(segmentFile, 64*1024)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			if !bytes.HasSuffix(line, []byte("\n")) {
				return nil, fmt.Errorf("%w: sealed segment %s has a partial first line", ErrCorruptStore, segmentName)
			}
			if err := probeLegacyGenesisFormat(line); err != nil {
				return nil, err
			}
			var parsedLine sealedLine
			if err := json.Unmarshal(line, &parsedLine); err != nil {
				return nil, fmt.Errorf("%w: parse line in segment %s: %w", ErrCorruptStore, segmentName, err)
			}
			if parsedLine.Type != "seal" {
				parsedCell := parsedLine.Cell
				return &parsedCell, nil
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return nil, fmt.Errorf("%w: read sealed segment %s: %w", ErrStoreIO, segmentName, readErr)
		}
	}
	return nil, fmt.Errorf("%w: sealed segment %s has no cell lines", ErrCorruptStore, segmentName)
}

func readGenesisCellFromActiveSegment(dir string) (*Cell, error) {
	activeDir := filepath.Join(dir, "active")
	segmentNames, err := listActiveSegmentNames(activeDir)
	if err != nil {
		return nil, err
	}
	if len(segmentNames) == 0 {
		return nil, fmt.Errorf("%w: read active segment: no active segment file in %s", ErrCorruptStore, activeDir)
	}
	if len(segmentNames) > 1 {
		return nil, fmt.Errorf("%w: multiple active segment files in %s: %s", ErrCorruptStore, activeDir, strings.Join(segmentNames, ", "))
	}
	segmentName := segmentNames[0]
	segmentFile, err := os.Open(filepath.Join(activeDir, segmentName))
	if err != nil {
		return nil, fmt.Errorf("%w: read active segment: %w", ErrStoreIO, err)
	}
	defer segmentFile.Close()
	reader := bufio.NewReaderSize(segmentFile, 64*1024)
	var pendingCells []*Cell
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			if !bytes.HasSuffix(line, []byte("\n")) {
				break
			}
			if err := probeLegacyGenesisFormat(line); err != nil {
				return nil, err
			}
			var parsedLine activeLine
			if err := json.Unmarshal(line, &parsedLine); err != nil {
				return nil, fmt.Errorf("%w: parse active line: %w", ErrCorruptStore, err)
			}
			if parsedLine.Type == "commit" {
				if genesisCell := findCommittedGenesisCell(pendingCells, parsedLine.IDs); genesisCell != nil {
					return genesisCell, nil
				}
				pendingCells = nil
			} else {
				parsedCell := parsedLine.Cell
				pendingCells = append(pendingCells, &parsedCell)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return nil, fmt.Errorf("%w: read active segment: %w", ErrStoreIO, readErr)
		}
	}
	return nil, fmt.Errorf("%w: genesis cell in active segment %s is not committed", ErrCorruptStore, segmentName)
}

func findCommittedGenesisCell(pendingCells []*Cell, committedIDs []string) *Cell {
	for _, pendingCell := range pendingCells {
		if pendingCell.Kind != genesisKind {
			continue
		}
		for _, committedID := range committedIDs {
			if pendingCell.ID == committedID {
				return pendingCell
			}
		}
	}
	return nil
}

func probeLegacyGenesisFormat(line []byte) error {
	var probe struct {
		Payload json.RawMessage `json:"payload"`
	}
	if json.Unmarshal(line, &probe) != nil || len(probe.Payload) == 0 {
		return nil
	}
	var formatProbe struct {
		Format *int `json:"format"`
	}
	if json.Unmarshal(probe.Payload, &formatProbe) != nil || formatProbe.Format == nil {
		return nil
	}
	if *formatProbe.Format != genesisFormat {
		return fmt.Errorf("%w: unsupported genesis format %d; the store must be recreated in a new store", ErrKindGenesisMismatch, *formatProbe.Format)
	}
	return nil
}

func extractGenesisPayload(cell *Cell) (genesisPayload, error) {
	if cell.Kind != genesisKind {
		return genesisPayload{}, fmt.Errorf("%w: cell %s kind %q, want %q", ErrCorruptStore, cell.ID, cell.Kind, genesisKind)
	}
	var payload genesisPayload
	if err := json.Unmarshal(cell.Payload, &payload); err != nil {
		return genesisPayload{}, fmt.Errorf("%w: parse genesis payload: %w", ErrCorruptStore, err)
	}
	if payload.Format != genesisFormat {
		return genesisPayload{}, fmt.Errorf("%w: unsupported genesis format %d; the store must be recreated in a new store", ErrKindGenesisMismatch, payload.Format)
	}
	if len(payload.Contracts) == 0 {
		return genesisPayload{}, fmt.Errorf("%w: pre-contract store must be recreated in a new store (stored format %d)", ErrKindGenesisMismatch, payload.Format)
	}
	if payload.DisableHash {
		if !matchesNumericCellSeq(cell, 0) {
			return genesisPayload{}, fmt.Errorf("%w: genesis cell %s seq %q with hash fields breaks numeric sequence at 0", ErrCorruptStore, cell.ID, cell.Seq)
		}
		return payload, nil
	}
	if cell.PrevHash != zeroSeqHash || cell.Seq != cell.ContentHash || cell.ContentHash != ComputeCellHash(cell) {
		return genesisPayload{}, fmt.Errorf("%w: cell %s content hash mismatch", ErrCorruptStore, cell.ID)
	}
	return payload, nil
}
