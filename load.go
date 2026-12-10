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
	"strings"
)

type currentPointer struct {
	Manifest string `json:"manifest"`
}

func initializeDurableDB(db *DB) error {
	dirStat, statErr := os.Stat(db.dir)
	if statErr == nil && !dirStat.IsDir() {
		return fmt.Errorf("%w: store path %s is not a directory", ErrStoreIO, db.dir)
	}
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("%w: stat store directory: %w", ErrStoreIO, statErr)
	}
	if err := os.MkdirAll(filepath.Join(db.dir, "segments"), 0o755); err != nil {
		return fmt.Errorf("%w: create segments directory: %w", ErrStoreIO, err)
	}
	if err := os.MkdirAll(filepath.Join(db.dir, "active"), 0o755); err != nil {
		return fmt.Errorf("%w: create active directory: %w", ErrStoreIO, err)
	}
	lockFile, err := acquireWriterLock(db.dir)
	if err != nil {
		return err
	}
	db.lockFile = lockFile
	currentPath := filepath.Join(db.dir, "CURRENT.json")
	if _, err := os.Stat(currentPath); errors.Is(err, os.ErrNotExist) {
		return initializeFreshStore(db)
	}
	if err != nil {
		return fmt.Errorf("%w: stat CURRENT: %w", ErrStoreIO, err)
	}
	genesis, err := readGenesisPayload(db.dir)
	if err != nil {
		return err
	}
	effectiveContracts, err := readEffectiveContracts(db.dir, genesis.Contracts)
	if err != nil {
		return err
	}
	if err := compareGenesisContracts(effectiveContracts, db.storedContracts); err != nil {
		return err
	}
	if genesis.MaxPayloadBytes != db.maxPayloadBytes {
		return fmt.Errorf("%w: payload limit mismatch: stored %d, supplied %d", ErrPayloadLimitMismatch, genesis.MaxPayloadBytes, db.maxPayloadBytes)
	}
	return loadExistingStore(db)
}

func initializeFreshStore(db *DB) error {
	manifestPath := filepath.Join(db.dir, "MANIFEST-000001.jsonl")
	if manifestBytes, err := os.ReadFile(manifestPath); err == nil {
		existingEdits, _, parseErr := parseManifestEdits(manifestBytes)
		if parseErr != nil {
			return parseErr
		}
		for _, edit := range existingEdits {
			if edit.Type == "seal" {
				return fmt.Errorf("%w: CURRENT is missing but sealed segments exist in %s", ErrCorruptStore, db.dir)
			}
		}
		if err := os.WriteFile(manifestPath, nil, 0o600); err != nil {
			return fmt.Errorf("%w: reset incomplete manifest: %w", ErrStoreIO, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: stat MANIFEST: %w", ErrStoreIO, err)
	}
	activeDir := filepath.Join(db.dir, "active")
	if err := removeIncompleteActiveSegments(activeDir); err != nil {
		return err
	}
	activeSegmentName, err := newLevelSegmentName()
	if err != nil {
		return err
	}
	db.activeSegment = activeSegmentName
	if err := appendManifestEdit(db, manifestEdit{Type: "snapshot"}); err != nil {
		return err
	}
	genesisCell, err := createGenesisCell(db.sealCells, db.sealBytes, db.maxPayloadBytes, db.storedContracts)
	if err != nil {
		return err
	}
	if err := openActiveFile(db); err != nil {
		return err
	}
	writtenBytes, err := commitCandidateCells(db, []*Cell{genesisCell})
	if err != nil {
		return err
	}
	db.activeBytes = writtenBytes
	indexCellAndAdvanceLeaf(db, genesisCell)
	if err := writeCurrentPointer(db.dir); err != nil {
		return err
	}
	return syncDirectoryPath(db.dir)
}

func loadExistingStore(db *DB) error {
	pointerBytes, err := os.ReadFile(filepath.Join(db.dir, "CURRENT.json"))
	if err != nil {
		return fmt.Errorf("%w: read CURRENT: %w", ErrStoreIO, err)
	}
	var pointer currentPointer
	if err := json.Unmarshal(pointerBytes, &pointer); err != nil {
		return fmt.Errorf("%w: parse CURRENT: %w", ErrCorruptStore, err)
	}
	manifestName := filepath.Base(pointer.Manifest)
	if manifestName == "." {
		return fmt.Errorf("%w: CURRENT names no manifest", ErrCorruptStore)
	}
	manifestPath := filepath.Join(db.dir, manifestName)
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("%w: read MANIFEST: %w", ErrStoreIO, err)
	}
	edits, committedManifestBytes, err := parseManifestEdits(manifestBytes)
	if err != nil {
		return err
	}
	if committedManifestBytes < int64(len(manifestBytes)) {
		if err := truncateFileSync(manifestPath, committedManifestBytes); err != nil {
			return err
		}
	}
	var expectedSeq int64
	var latestForkEdit *manifestEdit
	var latestForkEditSeq int64
	for _, edit := range edits {
		if edit.Type == "fork" {
			forkEdit := edit
			latestForkEdit = &forkEdit
			latestForkEditSeq = expectedSeq
			if len(edit.Contracts) > 0 {
				db.recordForkContractSet(expectedSeq, edit.Contracts)
				db.storedContracts = copyStoredContracts(edit.Contracts)
			}
			if _, exists := db.byID[edit.FromRef]; exists {
				db.leaf = edit.FromRef
			}
			continue
		}
		if edit.Type != "seal" {
			continue
		}
		if db.sealedSegments[edit.Segment] {
			continue
		}
		if err := loadSealedSegment(db, edit, &expectedSeq); err != nil {
			return err
		}
	}
	db.activeStartSeq = expectedSeq
	if err := resolveActiveSegmentName(db); err != nil {
		return err
	}
	if err := openActiveFile(db); err != nil {
		return err
	}
	committedBytes, duplicateBytes, activeFileSize, err := loadCommittedActiveSegment(db, &expectedSeq)
	if err != nil {
		return err
	}
	if committedBytes < activeFileSize {
		if err := db.activeFile.Truncate(committedBytes); err != nil {
			return fmt.Errorf("%w: truncate active segment: %w", ErrStoreIO, err)
		}
		if err := db.activeFile.Sync(); err != nil {
			return fmt.Errorf("%w: sync active segment: %w", ErrStoreIO, err)
		}
	}
	db.nextSeq = expectedSeq
	if duplicateBytes > 0 {
		activeBytes, err := rotateActiveSegmentAfterDuplicateLoad(db, duplicateBytes, committedBytes)
		if err != nil {
			return err
		}
		db.activeBytes = activeBytes
	} else {
		if _, err := db.activeFile.Seek(committedBytes, io.SeekStart); err != nil {
			return fmt.Errorf("%w: seek active segment: %w", ErrStoreIO, err)
		}
		db.activeBytes = committedBytes
	}
	if len(db.order) > 0 {
		db.leaf = db.order[len(db.order)-1]
	}
	restoreLeafPosition(db)
	applyLatestForkEditLeaf(db, latestForkEdit, latestForkEditSeq)
	rebuildKVView(db)
	return nil
}

func loadSealedSegment(db *DB, edit manifestEdit, expectedSeq *int64) error {
	segmentPath := filepath.Join(db.dir, "segments", filepath.Base(edit.Segment))
	segmentFile, err := os.Open(segmentPath)
	if err != nil {
		return fmt.Errorf("%w: read sealed segment %s: %w", ErrStoreIO, edit.Segment, err)
	}
	defer segmentFile.Close()
	reader := bufio.NewReaderSize(segmentFile, 64*1024)
	var pendingCells []*Cell
	var digests [][32]byte
	var cellBytesTotal int64
	var trailer segmentTrailer
	seenTrailer := false
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			if !bytes.HasSuffix(line, []byte("\n")) {
				return fmt.Errorf("%w: sealed segment %s has a partial final line", ErrCorruptStore, edit.Segment)
			}
			var parsedLine sealedLine
			if err := json.Unmarshal(line, &parsedLine); err != nil {
				return fmt.Errorf("%w: parse line in segment %s: %w", ErrCorruptStore, edit.Segment, err)
			}
			if parsedLine.Type == "seal" {
				trailer = segmentTrailer{Type: parsedLine.Type, Segment: parsedLine.Segment, SeqLo: parsedLine.SeqLo, SeqHi: parsedLine.SeqHi, Cells: parsedLine.Cells, Bytes: parsedLine.Bytes, MerkleRoot: parsedLine.MerkleRoot, PrevSeal: parsedLine.PrevSeal}
				seenTrailer = true
				break
			}
			digests = append(digests, hashSealedCellLine(line))
			cellBytesTotal += int64(len(line))
			parsedCell := parsedLine.Cell
			pendingCells = append(pendingCells, &parsedCell)
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return fmt.Errorf("%w: read sealed segment %s: %w", ErrStoreIO, edit.Segment, readErr)
		}
	}
	if !seenTrailer {
		return fmt.Errorf("%w: sealed segment %s has no trailer", ErrCorruptStore, edit.Segment)
	}
	if trailingLine, readErr := reader.ReadBytes('\n'); len(trailingLine) > 0 || readErr == nil {
		return fmt.Errorf("%w: sealed segment %s has lines after its trailer", ErrCorruptStore, edit.Segment)
	}
	if trailer.Cells != len(pendingCells) {
		return fmt.Errorf("%w: seal trailer cell count mismatch for segment %s", ErrCorruptStore, edit.Segment)
	}
	if len(pendingCells) > 0 && (pendingCells[0].Seq != trailer.SeqLo || pendingCells[len(pendingCells)-1].Seq != trailer.SeqHi) {
		return fmt.Errorf("%w: seal trailer seq range mismatch for segment %s", ErrCorruptStore, edit.Segment)
	}
	if trailer.Segment != edit.Segment || trailer.SeqLo != edit.SeqLo || trailer.SeqHi != edit.SeqHi || trailer.Cells != edit.Cells || trailer.Bytes != edit.Bytes || trailer.MerkleRoot != edit.MerkleRoot {
		return fmt.Errorf("%w: seal trailer mismatch for segment %s", ErrCorruptStore, edit.Segment)
	}
	if trailer.PrevSeal != db.prevSeal {
		return fmt.Errorf("%w: seal chain mismatch for segment %s", ErrCorruptStore, edit.Segment)
	}
	if cellBytesTotal != trailer.Bytes {
		return fmt.Errorf("%w: segment %s byte count mismatch", ErrCorruptStore, edit.Segment)
	}
	if combineLeafDigests(digests) != trailer.MerkleRoot {
		return fmt.Errorf("%w: segment %s merkle root mismatch", ErrCorruptStore, edit.Segment)
	}
	for _, cell := range pendingCells {
		if err := indexLoadedCell(db, cell, expectedSeq); err != nil {
			return err
		}
	}
	db.sealedSegments[edit.Segment] = true
	db.prevSeal = edit.MerkleRoot
	return nil
}

type sealedLine struct {
	Type       string `json:"type"`
	Segment    string `json:"segment"`
	SeqLo      int64  `json:"seqLo"`
	SeqHi      int64  `json:"seqHi"`
	Cells      int    `json:"cells"`
	Bytes      int64  `json:"bytes"`
	MerkleRoot string `json:"merkleRoot"`
	PrevSeal   string `json:"prevSeal"`
	Cell
}

func loadCommittedActiveSegment(db *DB, expectedSeq *int64) (int64, int64, int64, error) {
	if _, err := db.activeFile.Seek(0, io.SeekStart); err != nil {
		return 0, 0, 0, fmt.Errorf("%w: seek active segment: %w", ErrStoreIO, err)
	}
	activeStat, err := db.activeFile.Stat()
	if err != nil {
		return 0, 0, 0, fmt.Errorf("%w: stat active segment: %w", ErrStoreIO, err)
	}
	reader := bufio.NewReaderSize(db.activeFile, 64*1024)
	var pendingCells []*Cell
	var committedBytes int64
	var duplicateBytes int64
	var offset int64
	seenNewCell := false
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) == 0 {
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return 0, 0, 0, fmt.Errorf("%w: read active segment: %w", ErrStoreIO, readErr)
			}
			break
		}
		if !bytes.HasSuffix(line, []byte("\n")) {
			break
		}
		var parsedLine activeLine
		if err := json.Unmarshal(line, &parsedLine); err != nil {
			return 0, 0, 0, fmt.Errorf("%w: parse active line: %w", ErrCorruptStore, err)
		}
		offset += int64(len(line))
		if parsedLine.Type == "commit" {
			if len(parsedLine.IDs) != len(pendingCells) {
				return 0, 0, 0, fmt.Errorf("%w: commit marker covers %d cells for %d pending lines", ErrCorruptStore, len(parsedLine.IDs), len(pendingCells))
			}
			batchHasDuplicateCell := false
			batchHasNewCell := false
			for index, cell := range pendingCells {
				if parsedLine.IDs[index] != cell.ID {
					return 0, 0, 0, fmt.Errorf("%w: commit marker id mismatch at pending index %d", ErrCorruptStore, index)
				}
				if cell.Seq < *expectedSeq {
					if err := validateDuplicateSealedCell(db, cell); err != nil {
						return 0, 0, 0, err
					}
					batchHasDuplicateCell = true
					continue
				}
				if err := indexLoadedCell(db, cell, expectedSeq); err != nil {
					return 0, 0, 0, err
				}
				batchHasNewCell = true
			}
			pendingCells = nil
			committedBytes = offset
			if batchHasDuplicateCell && !batchHasNewCell && !seenNewCell {
				duplicateBytes = offset
			}
			if batchHasNewCell {
				seenNewCell = true
			}
			continue
		}
		parsedCell := parsedLine.Cell
		pendingCells = append(pendingCells, &parsedCell)
	}
	return committedBytes, duplicateBytes, activeStat.Size(), nil
}

type activeLine struct {
	Type string   `json:"type"`
	IDs  []string `json:"ids"`
	Cell
}

func indexLoadedCell(db *DB, cell *Cell, expectedSeq *int64) error {
	if cell.Seq != *expectedSeq {
		return fmt.Errorf("%w: cell %s seq %d breaks contiguity at %d", ErrCorruptStore, cell.ID, cell.Seq, *expectedSeq)
	}
	*expectedSeq++
	if cell.ContentHash != ComputeCellHash(cell) {
		return fmt.Errorf("%w: cell %s content hash mismatch", ErrCorruptStore, cell.ID)
	}
	if cell.Seq == 0 && cell.Kind != genesisKind {
		return fmt.Errorf("%w: cell %s at seq 0 is not a genesis cell", ErrCorruptStore, cell.ID)
	}
	if cell.Seq == 0 && cell.Kind == genesisKind {
		var payload genesisPayload
		if err := json.Unmarshal(cell.Payload, &payload); err == nil && len(payload.Contracts) > 0 {
			db.recordForkContractSet(0, payload.Contracts)
		}
	}
	if cell.Seq != 0 {
		effectiveEntry, contractExists := findStoredContractEntry(db.contractsEffectiveAtSeq(cell.Seq), cell.Kind)
		if !contractExists {
			return fmt.Errorf("%w: cell %s kind %q has no registered contract", ErrCorruptStore, cell.ID, cell.Kind)
		}
		validationContract := runtimeContract{stored: effectiveEntry}
		if currentRuntime, exists := db.contracts[cell.Kind]; exists && currentRuntime.stored.Hash == effectiveEntry.Hash {
			validationContract.prototypeType = currentRuntime.prototypeType
		}
		if err := validatePayloadAgainstContract(validationContract, cell.Payload); err != nil {
			return fmt.Errorf("%w: cell %s: %w", ErrCorruptStore, cell.ID, err)
		}
		if cell.Kind == forkKind {
			var payload forkPayload
			if err := json.Unmarshal(cell.Payload, &payload); err != nil {
				return fmt.Errorf("%w: cell %s: %w", ErrCorruptStore, cell.ID, err)
			}
			if len(payload.Contracts) > 0 {
				db.recordForkContractSet(cell.Seq, payload.Contracts)
			}
		}
	}
	if db.seenIDs[cell.ID] {
		return fmt.Errorf("%w: duplicate cell id %s", ErrCorruptStore, cell.ID)
	}
	stagedDeps := make(map[string]bool, len(cell.Deps))
	for _, depRef := range cell.Deps {
		depID := string(depRef)
		if stagedDeps[depID] {
			return fmt.Errorf("%w: cell %s dep %q is duplicated", ErrCorruptStore, cell.ID, depID)
		}
		stagedDeps[depID] = true
		if !db.seenIDs[depID] {
			return fmt.Errorf("%w: cell %s dep %q does not resolve", ErrCorruptStore, cell.ID, depID)
		}
	}
	stagedConsumes := make(map[string]bool, len(cell.Consumes))
	for _, consumedRef := range cell.Consumes {
		consumedID := string(consumedRef)
		if consumedID == cell.ID {
			return fmt.Errorf("%w: cell %s consumes itself", ErrCorruptStore, cell.ID)
		}
		if db.consumed[consumedID] || stagedConsumes[consumedID] {
			return fmt.Errorf("%w: %w: cell %s consumes ref %q already consumed", ErrCorruptStore, ErrAlreadyConsumed, cell.ID, consumedID)
		}
		stagedConsumes[consumedID] = true
	}
	for consumedID := range stagedConsumes {
		db.consumed[consumedID] = true
	}
	db.seenIDs[cell.ID] = true
	if cell.ParentID != "" {
		if _, parentExists := db.byID[cell.ParentID]; !parentExists {
			db.quarantined = append(db.quarantined, cell)
			return nil
		}
	}
	if _, duplicate := db.byID[cell.ID]; duplicate {
		return fmt.Errorf("%w: duplicate cell id %s", ErrCorruptStore, cell.ID)
	}
	indexCellAndAdvanceLeaf(db, cell)
	return nil
}

func listActiveSegmentNames(activeDir string) ([]string, error) {
	entries, err := os.ReadDir(activeDir)
	if err != nil {
		return nil, fmt.Errorf("%w: list active segments in %s: %w", ErrStoreIO, activeDir, err)
	}
	segmentNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".jsonl") {
			segmentNames = append(segmentNames, entry.Name())
		}
	}
	return segmentNames, nil
}

func resolveActiveSegmentName(db *DB) error {
	activeDir := filepath.Join(db.dir, "active")
	segmentNames, err := listActiveSegmentNames(activeDir)
	if err != nil {
		return err
	}
	switch len(segmentNames) {
	case 0:
		segmentName, err := newLevelSegmentName()
		if err != nil {
			return err
		}
		db.activeSegment = segmentName
		return nil
	case 1:
		db.activeSegment = segmentNames[0]
		return nil
	default:
		return fmt.Errorf("%w: multiple active segment files in %s: %s", ErrCorruptStore, activeDir, strings.Join(segmentNames, ", "))
	}
}

func removeIncompleteActiveSegments(activeDir string) error {
	segmentNames, err := listActiveSegmentNames(activeDir)
	if err != nil {
		return err
	}
	for _, segmentName := range segmentNames {
		if err := os.Remove(filepath.Join(activeDir, segmentName)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("%w: remove incomplete active segment %s: %w", ErrStoreIO, segmentName, err)
		}
	}
	if len(segmentNames) == 0 {
		return nil
	}
	return syncDirectoryPath(activeDir)
}

func openActiveFile(db *DB) error {
	if db.activeSegment == "" {
		if err := resolveActiveSegmentName(db); err != nil {
			return err
		}
	}
	activePath := filepath.Join(db.dir, "active", db.activeSegment)
	activeFile, err := os.OpenFile(activePath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("%w: open active segment: %w", ErrStoreIO, err)
	}
	if err := syncDirectoryPath(filepath.Dir(activePath)); err != nil {
		activeFile.Close()
		return err
	}
	if _, err := activeFile.Seek(0, io.SeekEnd); err != nil {
		activeFile.Close()
		return fmt.Errorf("%w: seek active segment: %w", ErrStoreIO, err)
	}
	db.activeFile = activeFile
	return nil
}

func writeCurrentPointer(dir string) error {
	pointerLine, err := json.Marshal(currentPointer{Manifest: "MANIFEST-000001.jsonl"})
	if err != nil {
		return fmt.Errorf("%w: marshal CURRENT: %w", ErrMarshalFailed, err)
	}
	stagePath := filepath.Join(dir, "CURRENT.json.stage")
	if err := writeFileSync(stagePath, append(pointerLine, '\n')); err != nil {
		return err
	}
	if err := os.Rename(stagePath, filepath.Join(dir, "CURRENT.json")); err != nil {
		return fmt.Errorf("%w: install CURRENT: %w", ErrStoreIO, err)
	}
	return syncDirectoryPath(dir)
}

func marshalCommitMarker(ids []string) ([]byte, error) {
	markerLine, err := json.Marshal(commitMarker{Type: "commit", IDs: ids})
	if err != nil {
		return nil, fmt.Errorf("%w: marshal commit marker: %w", ErrMarshalFailed, err)
	}
	return append(markerLine, '\n'), nil
}

func parseManifestEdits(manifestBytes []byte) ([]manifestEdit, int64, error) {
	var edits []manifestEdit
	var committedBytes int64
	for _, line := range splitRawLines(manifestBytes) {
		if !bytes.HasSuffix(line, []byte("\n")) {
			break
		}
		if len(bytes.TrimSpace(line)) == 0 {
			committedBytes += int64(len(line))
			continue
		}
		var edit manifestEdit
		if err := json.Unmarshal(line, &edit); err != nil {
			return nil, 0, fmt.Errorf("%w: parse manifest edit: %w", ErrCorruptStore, err)
		}
		edits = append(edits, edit)
		committedBytes += int64(len(line))
	}
	return edits, committedBytes, nil
}

func truncateFileSync(path string, size int64) error {
	fileHandle, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("%w: open %s for truncate: %w", ErrStoreIO, filepath.Base(path), err)
	}
	defer fileHandle.Close()
	if err := fileHandle.Truncate(size); err != nil {
		return fmt.Errorf("%w: truncate %s: %w", ErrStoreIO, filepath.Base(path), err)
	}
	if err := fileHandle.Sync(); err != nil {
		return fmt.Errorf("%w: sync %s: %w", ErrStoreIO, filepath.Base(path), err)
	}
	return nil
}

func splitRawLines(rawBytes []byte) [][]byte {
	var lines [][]byte
	start := 0
	for index, b := range rawBytes {
		if b == '\n' {
			lines = append(lines, rawBytes[start:index+1])
			start = index + 1
		}
	}
	if start < len(rawBytes) {
		lines = append(lines, rawBytes[start:])
	}
	return lines
}
