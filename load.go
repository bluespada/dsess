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
)

type currentPointer struct {
	Manifest string `json:"manifest"`
}

func initializeDurableDB(db *DB) error {
	dirStat, statErr := os.Stat(db.dir)
	if statErr == nil && !dirStat.IsDir() {
		return fmt.Errorf("store path %s is not a directory", db.dir)
	}
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("stat store directory: %w", statErr)
	}
	if err := os.MkdirAll(filepath.Join(db.dir, "segments"), 0o755); err != nil {
		return fmt.Errorf("create segments directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(db.dir, "active"), 0o755); err != nil {
		return fmt.Errorf("create active directory: %w", err)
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
		return fmt.Errorf("stat CURRENT: %w", err)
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
				return fmt.Errorf("CURRENT is missing but sealed segments exist in %s", db.dir)
			}
		}
		if err := os.WriteFile(manifestPath, nil, 0o600); err != nil {
			return fmt.Errorf("reset incomplete manifest: %w", err)
		}
		activePath := filepath.Join(db.dir, "active", formatSegmentFileName(0))
		if err := os.Remove(activePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove incomplete active segment: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat MANIFEST: %w", err)
	}
	if err := appendManifestEdit(db, manifestEdit{Type: "snapshot"}); err != nil {
		return err
	}
	genesisCell, err := createGenesisCell(db.sealCells, db.sealBytes)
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
		return fmt.Errorf("read CURRENT: %w", err)
	}
	var pointer currentPointer
	if err := json.Unmarshal(pointerBytes, &pointer); err != nil {
		return fmt.Errorf("parse CURRENT: %w", err)
	}
	manifestName := filepath.Base(pointer.Manifest)
	if manifestName == "." {
		return fmt.Errorf("CURRENT names no manifest")
	}
	manifestPath := filepath.Join(db.dir, manifestName)
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read MANIFEST: %w", err)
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
	for _, edit := range edits {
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
	if err := openActiveFile(db); err != nil {
		return err
	}
	committedBytes, activeFileSize, err := loadCommittedActiveSegment(db, &expectedSeq)
	if err != nil {
		return err
	}
	if committedBytes < activeFileSize {
		if err := db.activeFile.Truncate(committedBytes); err != nil {
			return fmt.Errorf("truncate active segment: %w", err)
		}
		if err := db.activeFile.Sync(); err != nil {
			return fmt.Errorf("sync active segment: %w", err)
		}
	}
	if _, err := db.activeFile.Seek(committedBytes, io.SeekStart); err != nil {
		return fmt.Errorf("seek active segment: %w", err)
	}
	db.activeBytes = committedBytes
	db.nextSeq = expectedSeq
	if len(db.order) > 0 {
		db.leaf = db.order[len(db.order)-1]
	}
	restoreLeafPosition(db)
	rebuildKVView(db)
	return nil
}

func loadSealedSegment(db *DB, edit manifestEdit, expectedSeq *int64) error {
	segmentPath := filepath.Join(db.dir, "segments", filepath.Base(edit.Segment))
	segmentFile, err := os.Open(segmentPath)
	if err != nil {
		return fmt.Errorf("read sealed segment %s: %w", edit.Segment, err)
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
				return fmt.Errorf("sealed segment %s has a partial final line", edit.Segment)
			}
			var parsedLine sealedLine
			if err := json.Unmarshal(line, &parsedLine); err != nil {
				return fmt.Errorf("parse line in segment %s: %w", edit.Segment, err)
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
			return fmt.Errorf("read sealed segment %s: %w", edit.Segment, readErr)
		}
	}
	if !seenTrailer {
		return fmt.Errorf("sealed segment %s has no trailer", edit.Segment)
	}
	if trailingLine, readErr := reader.ReadBytes('\n'); len(trailingLine) > 0 || readErr == nil {
		return fmt.Errorf("sealed segment %s has lines after its trailer", edit.Segment)
	}
	if trailer.Cells != len(pendingCells) {
		return fmt.Errorf("seal trailer cell count mismatch for segment %s", edit.Segment)
	}
	if len(pendingCells) > 0 && (pendingCells[0].Seq != trailer.SeqLo || pendingCells[len(pendingCells)-1].Seq != trailer.SeqHi) {
		return fmt.Errorf("seal trailer seq range mismatch for segment %s", edit.Segment)
	}
	if trailer.Segment != edit.Segment || trailer.SeqLo != edit.SeqLo || trailer.SeqHi != edit.SeqHi || trailer.Cells != edit.Cells || trailer.Bytes != edit.Bytes || trailer.MerkleRoot != edit.MerkleRoot {
		return fmt.Errorf("seal trailer mismatch for segment %s", edit.Segment)
	}
	if trailer.PrevSeal != db.prevSeal {
		return fmt.Errorf("seal chain mismatch for segment %s", edit.Segment)
	}
	if cellBytesTotal != trailer.Bytes {
		return fmt.Errorf("segment %s byte count mismatch", edit.Segment)
	}
	if combineLeafDigests(digests) != trailer.MerkleRoot {
		return fmt.Errorf("segment %s merkle root mismatch", edit.Segment)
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

func loadCommittedActiveSegment(db *DB, expectedSeq *int64) (int64, int64, error) {
	if _, err := db.activeFile.Seek(0, io.SeekStart); err != nil {
		return 0, 0, fmt.Errorf("seek active segment: %w", err)
	}
	activeBytesAll, err := io.ReadAll(db.activeFile)
	if err != nil {
		return 0, 0, fmt.Errorf("read active segment: %w", err)
	}
	fileSize := int64(len(activeBytesAll))
	lines := splitRawLines(activeBytesAll)
	var pendingCells []*Cell
	var committedBytes int64
	var offset int64
	for _, line := range lines {
		if !bytes.HasSuffix(line, []byte("\n")) {
			break
		}
		var parsedLine activeLine
		if err := json.Unmarshal(line, &parsedLine); err != nil {
			return 0, 0, fmt.Errorf("parse active line: %w", err)
		}
		if parsedLine.Type == "commit" {
			if len(parsedLine.IDs) != len(pendingCells) {
				return 0, 0, fmt.Errorf("commit marker covers %d cells for %d pending lines", len(parsedLine.IDs), len(pendingCells))
			}
			for index, cell := range pendingCells {
				if parsedLine.IDs[index] != cell.ID {
					return 0, 0, fmt.Errorf("commit marker id mismatch at pending index %d", index)
				}
			}
			for _, cell := range pendingCells {
				if err := indexLoadedCell(db, cell, expectedSeq); err != nil {
					return 0, 0, err
				}
			}
			pendingCells = nil
			offset += int64(len(line))
			committedBytes = offset
			continue
		}
		parsedCell := parsedLine.Cell
		pendingCells = append(pendingCells, &parsedCell)
		offset += int64(len(line))
	}
	return committedBytes, fileSize, nil
}

type activeLine struct {
	Type string   `json:"type"`
	IDs  []string `json:"ids"`
	Cell
}

func indexLoadedCell(db *DB, cell *Cell, expectedSeq *int64) error {
	if cell.Seq != *expectedSeq {
		return fmt.Errorf("cell %s seq %d breaks contiguity at %d", cell.ID, cell.Seq, *expectedSeq)
	}
	*expectedSeq++
	if cell.ContentHash != ComputeCellHash(cell) {
		return fmt.Errorf("cell %s content hash mismatch", cell.ID)
	}
	if cell.Seq == 0 && cell.Kind != genesisKind {
		return fmt.Errorf("cell %s at seq 0 is not a genesis cell", cell.ID)
	}
	if db.seenIDs[cell.ID] {
		return fmt.Errorf("duplicate cell id %s", cell.ID)
	}
	for _, depRef := range cell.Deps {
		if !db.seenIDs[string(depRef)] {
			return fmt.Errorf("cell %s dep %q does not resolve", cell.ID, string(depRef))
		}
	}
	stagedConsumes := make(map[string]bool, len(cell.Consumes))
	for _, consumedRef := range cell.Consumes {
		consumedID := string(consumedRef)
		if db.consumed[consumedID] || stagedConsumes[consumedID] {
			return fmt.Errorf("cell %s consumes ref %q already consumed", cell.ID, consumedID)
		}
		stagedConsumes[consumedID] = true
	}
	db.seenIDs[cell.ID] = true
	if cell.ParentID != "" {
		if _, parentExists := db.byID[cell.ParentID]; !parentExists {
			db.quarantined = append(db.quarantined, cell)
			return nil
		}
	}
	if _, duplicate := db.byID[cell.ID]; duplicate {
		return fmt.Errorf("duplicate cell id %s", cell.ID)
	}
	indexCellAndAdvanceLeaf(db, cell)
	return nil
}

func openActiveFile(db *DB) error {
	activePath := filepath.Join(db.dir, "active", formatSegmentFileName(db.activeStartSeq))
	activeFile, err := os.OpenFile(activePath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open active segment: %w", err)
	}
	if err := syncDirectoryPath(filepath.Dir(activePath)); err != nil {
		activeFile.Close()
		return err
	}
	if _, err := activeFile.Seek(0, io.SeekEnd); err != nil {
		activeFile.Close()
		return fmt.Errorf("seek active segment: %w", err)
	}
	db.activeFile = activeFile
	return nil
}

func writeCurrentPointer(dir string) error {
	pointerLine, err := json.Marshal(currentPointer{Manifest: "MANIFEST-000001.jsonl"})
	if err != nil {
		return fmt.Errorf("marshal CURRENT: %w", err)
	}
	stagePath := filepath.Join(dir, "CURRENT.json.stage")
	if err := writeFileSync(stagePath, append(pointerLine, '\n')); err != nil {
		return err
	}
	if err := os.Rename(stagePath, filepath.Join(dir, "CURRENT.json")); err != nil {
		return fmt.Errorf("install CURRENT: %w", err)
	}
	return syncDirectoryPath(dir)
}

func marshalCommitMarker(ids []string) ([]byte, error) {
	markerLine, err := json.Marshal(commitMarker{Type: "commit", IDs: ids})
	if err != nil {
		return nil, fmt.Errorf("marshal commit marker: %w", err)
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
			return nil, 0, fmt.Errorf("parse manifest edit: %w", err)
		}
		edits = append(edits, edit)
		committedBytes += int64(len(line))
	}
	return edits, committedBytes, nil
}

func truncateFileSync(path string, size int64) error {
	fileHandle, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open %s for truncate: %w", filepath.Base(path), err)
	}
	defer fileHandle.Close()
	if err := fileHandle.Truncate(size); err != nil {
		return fmt.Errorf("truncate %s: %w", filepath.Base(path), err)
	}
	if err := fileHandle.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", filepath.Base(path), err)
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
