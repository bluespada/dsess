package dsess

import (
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
		for _, editLine := range splitNonEmptyLines(manifestBytes) {
			var edit manifestEdit
			if err := json.Unmarshal(editLine, &edit); err != nil {
				return fmt.Errorf("parse manifest edit: %w", err)
			}
			if edit.Type == "seal" {
				return fmt.Errorf("CURRENT is missing but sealed segments exist in %s", db.dir)
			}
		}
		if err := os.WriteFile(manifestPath, nil, 0o600); err != nil {
			return fmt.Errorf("reset incomplete manifest: %w", err)
		}
		activePath := filepath.Join(db.dir, "active", segmentFileName(0))
		if err := os.Remove(activePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove incomplete active segment: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat MANIFEST: %w", err)
	}
	if err := appendManifestEdit(db, manifestEdit{Type: "snapshot", Gen: 1}); err != nil {
		return err
	}
	genesisCell, err := createGenesisCell(db.sealCells, db.sealBytes)
	if err != nil {
		return err
	}
	if err := openActiveFile(db); err != nil {
		return err
	}
	genesisLine, err := marshalCellLineBytes(genesisCell)
	if err != nil {
		return err
	}
	markerLine, err := marshalCommitMarker([]string{genesisCell.ID})
	if err != nil {
		return err
	}
	if _, err := db.activeFile.Write(append(genesisLine, markerLine...)); err != nil {
		return fmt.Errorf("write genesis cell: %w", err)
	}
	if err := db.activeFile.Sync(); err != nil {
		return fmt.Errorf("sync genesis cell: %w", err)
	}
	db.activeBytes = int64(len(genesisLine) + len(markerLine))
	indexCell(db, genesisCell)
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
	if manifestName == "" || manifestName == "." {
		return fmt.Errorf("CURRENT names no manifest")
	}
	manifestBytes, err := os.ReadFile(filepath.Join(db.dir, manifestName))
	if err != nil {
		return fmt.Errorf("read MANIFEST: %w", err)
	}
	var expectedSeq int64
	for _, editLine := range splitNonEmptyLines(manifestBytes) {
		var edit manifestEdit
		if err := json.Unmarshal(editLine, &edit); err != nil {
			return fmt.Errorf("parse manifest edit: %w", err)
		}
		if edit.Type != "seal" {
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
	committedBytes, err := replayActiveSegment(db, &expectedSeq)
	if err != nil {
		return err
	}
	if err := db.activeFile.Truncate(committedBytes); err != nil {
		return fmt.Errorf("truncate active segment: %w", err)
	}
	if _, err := db.activeFile.Seek(committedBytes, io.SeekStart); err != nil {
		return fmt.Errorf("seek active segment: %w", err)
	}
	if err := db.activeFile.Sync(); err != nil {
		return fmt.Errorf("sync active segment: %w", err)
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
	segmentBytes, err := os.ReadFile(segmentPath)
	if err != nil {
		return fmt.Errorf("read sealed segment %s: %w", edit.Segment, err)
	}
	lines := splitRawLines(segmentBytes)
	if len(lines) < 1 {
		return fmt.Errorf("sealed segment %s is empty", edit.Segment)
	}
	var trailer segmentTrailer
	if err := json.Unmarshal(bytes.TrimRight(lines[len(lines)-1], "\n"), &trailer); err != nil {
		return fmt.Errorf("parse seal trailer %s: %w", edit.Segment, err)
	}
	if trailer.Type != "seal" || trailer.Segment != edit.Segment || trailer.SeqLo != edit.SeqLo || trailer.SeqHi != edit.SeqHi || trailer.Cells != edit.Cells || trailer.Bytes != edit.Bytes || trailer.MerkleRoot != edit.MerkleRoot {
		return fmt.Errorf("seal trailer mismatch for segment %s", edit.Segment)
	}
	if trailer.PrevSeal != db.prevSeal {
		return fmt.Errorf("seal chain mismatch for segment %s", edit.Segment)
	}
	computedRoot := computeSegmentRoot(lines[:len(lines)-1])
	if computedRoot != trailer.MerkleRoot {
		return fmt.Errorf("segment %s merkle root mismatch", edit.Segment)
	}
	var cellBytesTotal int64
	for _, line := range lines[:len(lines)-1] {
		cellBytesTotal += int64(len(line))
		var cell Cell
		if err := json.Unmarshal(bytes.TrimRight(line, "\n"), &cell); err != nil {
			return fmt.Errorf("parse cell in segment %s: %w", edit.Segment, err)
		}
		if err := attachLoadedCell(db, &cell, expectedSeq); err != nil {
			return err
		}
	}
	if cellBytesTotal != trailer.Bytes {
		return fmt.Errorf("segment %s byte count mismatch", edit.Segment)
	}
	db.segments = append(db.segments, segmentRecord{file: edit.Segment, seqLo: edit.SeqLo, seqHi: edit.SeqHi, cells: edit.Cells, root: edit.MerkleRoot})
	db.prevSeal = edit.MerkleRoot
	return nil
}

func replayActiveSegment(db *DB, expectedSeq *int64) (int64, error) {
	if _, err := db.activeFile.Seek(0, io.SeekStart); err != nil {
		return 0, fmt.Errorf("seek active segment: %w", err)
	}
	activeBytesAll, err := io.ReadAll(db.activeFile)
	if err != nil {
		return 0, fmt.Errorf("read active segment: %w", err)
	}
	lines := splitRawLines(activeBytesAll)
	var pendingCells []*Cell
	var committedBytes int64
	var offset int64
	for _, line := range lines {
		if !bytes.HasSuffix(line, []byte("\n")) {
			break
		}
		var probe struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(bytes.TrimSuffix(line, []byte("\n")), &probe); err != nil {
			return 0, fmt.Errorf("parse active line: %w", err)
		}
		if probe.Type == "commit" {
			var marker commitMarker
			if err := json.Unmarshal(bytes.TrimSuffix(line, []byte("\n")), &marker); err != nil {
				return 0, fmt.Errorf("parse commit marker: %w", err)
			}
			if len(marker.IDs) != len(pendingCells) {
				return 0, fmt.Errorf("commit marker covers %d cells for %d pending lines", len(marker.IDs), len(pendingCells))
			}
			for index, cell := range pendingCells {
				if marker.IDs[index] != cell.ID {
					return 0, fmt.Errorf("commit marker id mismatch at pending index %d", index)
				}
			}
			for _, cell := range pendingCells {
				if err := attachLoadedCell(db, cell, expectedSeq); err != nil {
					return 0, err
				}
			}
			pendingCells = nil
			offset += int64(len(line))
			committedBytes = offset
			continue
		}
		var cell Cell
		if err := json.Unmarshal(bytes.TrimSuffix(line, []byte("\n")), &cell); err != nil {
			return 0, fmt.Errorf("parse active cell line: %w", err)
		}
		pendingCells = append(pendingCells, &cell)
		offset += int64(len(line))
	}
	return committedBytes, nil
}

func attachLoadedCell(db *DB, cell *Cell, expectedSeq *int64) error {
	if cell.Seq != *expectedSeq {
		return fmt.Errorf("cell %s seq %d breaks contiguity at %d", cell.ID, cell.Seq, *expectedSeq)
	}
	*expectedSeq++
	if cell.ParentID != "" {
		if _, parentExists := db.byID[cell.ParentID]; !parentExists {
			db.quarantined = append(db.quarantined, cell)
			return nil
		}
	}
	if _, duplicate := db.byID[cell.ID]; duplicate {
		return fmt.Errorf("duplicate cell id %s", cell.ID)
	}
	indexCell(db, cell)
	for _, consumedRef := range cell.Consumes {
		db.consumed[string(consumedRef)] = true
	}
	return nil
}

func openActiveFile(db *DB) error {
	activePath := filepath.Join(db.dir, "active", segmentFileName(db.activeStartSeq))
	activeFile, err := os.OpenFile(activePath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open active segment: %w", err)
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

func splitNonEmptyLines(rawBytes []byte) [][]byte {
	var lines [][]byte
	for _, line := range splitRawLines(rawBytes) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		lines = append(lines, trimmed)
	}
	return lines
}
