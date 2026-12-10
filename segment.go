package dsess

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type segmentTrailer struct {
	Type       string `json:"type"`
	Segment    string `json:"segment"`
	SeqLo      int64  `json:"seqLo"`
	SeqHi      int64  `json:"seqHi"`
	Cells      int    `json:"cells"`
	Bytes      int64  `json:"bytes"`
	MerkleRoot string `json:"merkleRoot"`
	PrevSeal   string `json:"prevSeal"`
}

type manifestEdit struct {
	Type       string `json:"type"`
	Segment    string `json:"segment,omitempty"`
	SeqLo      int64  `json:"seqLo,omitempty"`
	SeqHi      int64  `json:"seqHi,omitempty"`
	Cells      int    `json:"cells,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	MerkleRoot string `json:"merkleRoot,omitempty"`
}

type commitMarker struct {
	Type string   `json:"type"`
	IDs  []string `json:"ids"`
}

// SealActiveSegment seals the unsealed cells into one segment and writes its trailer line. A memory DB records the segment boundary without writing files. SealActiveSegment returns nil when no cell is unsealed.
func (db *DB) SealActiveSegment() error {
	if err := requireOpenDB(db); err != nil {
		return err
	}
	err := sealActiveSegmentLocked(db)
	if err != nil {
		db.sealErr = err
		return err
	}
	db.sealErr = nil
	return nil
}

func sealActiveSegmentLocked(db *DB) error {
	sealedCells := collectSealCells(db)
	if len(sealedCells) == 0 {
		if db.durable && db.activeFile == nil {
			if err := openActiveFile(db); err != nil {
				return err
			}
		}
		return nil
	}
	seqLo := sealedCells[0].Seq
	seqHi := sealedCells[len(sealedCells)-1].Seq
	segmentName := formatSegmentFileName(seqLo)
	var root string
	if db.durable {
		if db.sealedSegments[segmentName] {
			root = db.prevSeal
		} else {
			var err error
			root, err = writeSealedSegment(db, segmentName, sealedCells, seqLo, seqHi)
			if err != nil {
				return err
			}
			db.prevSeal = root
		}
		if err := replaceActiveSegmentFile(db); err != nil {
			if db.activeFile == nil {
				openActiveFile(db)
			}
			return err
		}
	} else {
		db.activeStartSeq = db.nextSeq
	}
	db.activeBytes = 0
	return nil
}

func collectSealCells(db *DB) []*Cell {
	acceptedStart := sort.Search(len(db.order), func(index int) bool {
		return db.byID[db.order[index]].Seq >= db.activeStartSeq
	})
	quarantinedStart := sort.Search(len(db.quarantined), func(index int) bool {
		return db.quarantined[index].Seq >= db.activeStartSeq
	})
	cells := make([]*Cell, 0, (len(db.order)-acceptedStart)+(len(db.quarantined)-quarantinedStart))
	acceptedIndex := acceptedStart
	quarantinedIndex := quarantinedStart
	for acceptedIndex < len(db.order) || quarantinedIndex < len(db.quarantined) {
		switch {
		case quarantinedIndex >= len(db.quarantined):
			cells = append(cells, db.byID[db.order[acceptedIndex]])
			acceptedIndex++
		case acceptedIndex >= len(db.order):
			cells = append(cells, db.quarantined[quarantinedIndex])
			quarantinedIndex++
		case db.byID[db.order[acceptedIndex]].Seq < db.quarantined[quarantinedIndex].Seq:
			cells = append(cells, db.byID[db.order[acceptedIndex]])
			acceptedIndex++
		default:
			cells = append(cells, db.quarantined[quarantinedIndex])
			quarantinedIndex++
		}
	}
	return cells
}

func writeSealedSegment(db *DB, segmentName string, sealedCells []*Cell, seqLo int64, seqHi int64) (string, error) {
	segmentsDir := filepath.Join(db.dir, "segments")
	segmentPath := filepath.Join(segmentsDir, segmentName)
	segmentFile, err := os.OpenFile(segmentPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("create sealed segment: %w", err)
	}
	bufferedWriter := bufio.NewWriterSize(segmentFile, 64*1024)
	digests := make([][32]byte, 0, len(sealedCells))
	var totalBytes int64
	for _, cell := range sealedCells {
		line, err := marshalCellLineBytes(cell)
		if err != nil {
			segmentFile.Close()
			return "", err
		}
		if _, err := bufferedWriter.Write(line); err != nil {
			segmentFile.Close()
			return "", fmt.Errorf("write sealed segment: %w", err)
		}
		digests = append(digests, hashSealedCellLine(line))
		totalBytes += int64(len(line))
	}
	root := combineLeafDigests(digests)
	trailer := segmentTrailer{
		Type:       "seal",
		Segment:    segmentName,
		SeqLo:      seqLo,
		SeqHi:      seqHi,
		Cells:      len(sealedCells),
		Bytes:      totalBytes,
		MerkleRoot: root,
		PrevSeal:   db.prevSeal,
	}
	trailerLine, err := json.Marshal(trailer)
	if err != nil {
		segmentFile.Close()
		return "", fmt.Errorf("marshal segment trailer: %w", err)
	}
	if _, err := bufferedWriter.Write(append(trailerLine, '\n')); err != nil {
		segmentFile.Close()
		return "", fmt.Errorf("write segment trailer: %w", err)
	}
	if err := bufferedWriter.Flush(); err != nil {
		segmentFile.Close()
		return "", fmt.Errorf("flush sealed segment: %w", err)
	}
	if err := segmentFile.Sync(); err != nil {
		segmentFile.Close()
		return "", fmt.Errorf("sync sealed segment: %w", err)
	}
	if err := segmentFile.Close(); err != nil {
		return "", fmt.Errorf("close sealed segment: %w", err)
	}
	if err := syncDirectoryPath(segmentsDir); err != nil {
		return "", err
	}
	edit := manifestEdit{Type: "seal", Segment: segmentName, SeqLo: seqLo, SeqHi: seqHi, Cells: len(sealedCells), Bytes: totalBytes, MerkleRoot: root}
	if err := appendManifestEdit(db, edit); err != nil {
		return "", err
	}
	db.sealedSegments[segmentName] = true
	return root, nil
}

func replaceActiveSegmentFile(db *DB) error {
	previousPath := filepath.Join(db.dir, "active", formatSegmentFileName(db.activeStartSeq))
	if db.activeFile != nil {
		if err := db.activeFile.Close(); err != nil {
			db.activeFile = nil
			openActiveFile(db)
			return fmt.Errorf("close sealed active segment: %w", err)
		}
		db.activeFile = nil
	}
	if err := os.Remove(previousPath); err != nil && !os.IsNotExist(err) {
		openActiveFile(db)
		return fmt.Errorf("remove sealed active segment: %w", err)
	}
	db.activeStartSeq = db.nextSeq
	if err := openActiveFile(db); err != nil {
		return err
	}
	return syncDirectoryPath(filepath.Join(db.dir, "active"))
}

func marshalCellLineBytes(cell *Cell) ([]byte, error) {
	type cellEnvelope Cell
	payload := cell.Payload
	if payload == nil {
		payload = json.RawMessage("null")
	}
	envelopeCell := cellEnvelope(*cell)
	envelopeCell.Payload = json.RawMessage("null")
	rawEnvelope, err := json.Marshal(envelopeCell)
	if err != nil {
		return nil, fmt.Errorf("marshal cell envelope: %w", err)
	}
	const nullPayloadField = `"payload":null`
	fieldIndex := bytes.Index(rawEnvelope, []byte(nullPayloadField))
	if fieldIndex < 0 {
		return nil, fmt.Errorf("marshal cell envelope: payload field missing")
	}
	line := make([]byte, 0, len(rawEnvelope)+len(payload))
	line = append(line, rawEnvelope[:fieldIndex]...)
	line = append(line, []byte("\"payload\":")...)
	line = append(line, payload...)
	line = append(line, rawEnvelope[fieldIndex+len(nullPayloadField):]...)
	line = append(line, '\n')
	return line, nil
}

func combineLeafDigests(digests [][32]byte) string {
	if len(digests) == 0 {
		emptyHash := sha256.Sum256(nil)
		return hex.EncodeToString(emptyHash[:])
	}
	for len(digests) > 1 {
		nextLevel := make([][32]byte, 0, (len(digests)+1)/2)
		for index := 0; index < len(digests); index += 2 {
			if index+1 == len(digests) {
				nextLevel = append(nextLevel, digests[index])
				continue
			}
			nextLevel = append(nextLevel, hashNodePair(digests[index], digests[index+1]))
		}
		digests = nextLevel
	}
	return hex.EncodeToString(digests[0][:])
}

func hashSealedCellLine(line []byte) [32]byte {
	hashState := sha256.New()
	hashState.Write([]byte("dsess-leaf-v1\x00"))
	hashState.Write(line)
	var digest [32]byte
	copy(digest[:], hashState.Sum(nil))
	return digest
}

func hashNodePair(left [32]byte, right [32]byte) [32]byte {
	hashState := sha256.New()
	hashState.Write(left[:])
	hashState.Write(right[:])
	var digest [32]byte
	copy(digest[:], hashState.Sum(nil))
	return digest
}

func formatSegmentFileName(seqLo int64) string {
	return fmt.Sprintf("seg-%020d.jsonl", seqLo)
}

func appendManifestEdit(db *DB, edit manifestEdit) error {
	editLine, err := json.Marshal(edit)
	if err != nil {
		return fmt.Errorf("marshal manifest edit: %w", err)
	}
	manifestPath := filepath.Join(db.dir, "MANIFEST-000001.jsonl")
	if existingBytes, readErr := os.ReadFile(manifestPath); readErr == nil {
		_, committedBytes, parseErr := parseManifestEdits(existingBytes)
		if parseErr != nil {
			return parseErr
		}
		if committedBytes < int64(len(existingBytes)) {
			if err := truncateFileSync(manifestPath, committedBytes); err != nil {
				return err
			}
		}
	} else if !os.IsNotExist(readErr) {
		return fmt.Errorf("read manifest: %w", readErr)
	}
	manifestFile, err := os.OpenFile(manifestPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open manifest: %w", err)
	}
	defer manifestFile.Close()
	if _, err := manifestFile.Write(append(editLine, '\n')); err != nil {
		return fmt.Errorf("write manifest edit: %w", err)
	}
	if err := manifestFile.Sync(); err != nil {
		return fmt.Errorf("sync manifest: %w", err)
	}
	return nil
}

func writeFileSync(path string, content []byte) error {
	fileHandle, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Base(path), err)
	}
	if _, err := fileHandle.Write(content); err != nil {
		fileHandle.Close()
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if err := fileHandle.Sync(); err != nil {
		fileHandle.Close()
		return fmt.Errorf("sync %s: %w", filepath.Base(path), err)
	}
	if err := fileHandle.Close(); err != nil {
		return fmt.Errorf("close %s: %w", filepath.Base(path), err)
	}
	return nil
}

func syncDirectoryPath(dir string) error {
	dirFile, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("open directory %s: %w", dir, err)
	}
	defer dirFile.Close()
	if err := dirFile.Sync(); err != nil {
		return fmt.Errorf("sync directory %s: %w", dir, err)
	}
	return nil
}
