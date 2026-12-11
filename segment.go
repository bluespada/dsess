package dsess

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/google/uuid"
	"lukechampine.com/blake3"
)

const (
	segmentLeafContext = "github.com/bluespada/dsess 2026-12-10 segment leaf hash v2"
	segmentNodeContext = "github.com/bluespada/dsess 2026-12-10 segment node hash v2"
)

type segmentTrailer struct {
	Type       string `json:"type"`
	Segment    string `json:"segment"`
	SeqLo      string `json:"seqLo"`
	SeqHi      string `json:"seqHi"`
	Cells      int    `json:"cells"`
	Bytes      int64  `json:"bytes"`
	MerkleRoot string `json:"merkleRoot"`
	PrevSeal   string `json:"prevSeal"`
}

type manifestEdit struct {
	Type       string           `json:"type"`
	Segment    string           `json:"segment,omitempty"`
	SeqLo      string           `json:"seqLo,omitempty"`
	SeqHi      string           `json:"seqHi,omitempty"`
	Cells      int              `json:"cells,omitempty"`
	Bytes      int64            `json:"bytes,omitempty"`
	MerkleRoot string           `json:"merkleRoot,omitempty"`
	LevelID    string           `json:"levelId,omitempty"`
	FromRef    string           `json:"fromRef,omitempty"`
	FromSeq    string           `json:"fromSeq,omitempty"`
	Contracts  []storedContract `json:"contracts,omitempty"`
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
	var root string
	if db.durable {
		if db.activeSegment == "" {
			if err := resolveActiveSegmentName(db); err != nil {
				return err
			}
		}
		segmentName := db.activeSegment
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
		return db.posByID[db.order[index]] >= db.activeStartSeq
	})
	quarantinedStart := sort.Search(len(db.quarantined), func(index int) bool {
		return db.posByID[db.quarantined[index].ID] >= db.activeStartSeq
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
		case db.posByID[db.order[acceptedIndex]] < db.posByID[db.quarantined[quarantinedIndex].ID]:
			cells = append(cells, db.byID[db.order[acceptedIndex]])
			acceptedIndex++
		default:
			cells = append(cells, db.quarantined[quarantinedIndex])
			quarantinedIndex++
		}
	}
	return cells
}

func validateDuplicateSealedCell(db *DB, cell *Cell) error {
	existingCell := db.byID[cell.ID]
	if existingCell == nil {
		for _, quarantinedCell := range db.quarantined {
			if quarantinedCell.ID == cell.ID {
				existingCell = quarantinedCell
				break
			}
		}
	}
	if existingCell == nil {
		return fmt.Errorf("%w: active cell %s duplicates seq %s with no sealed cell", ErrCorruptStore, cell.ID, cell.Seq)
	}
	hashMatches := db.disableHash || (cell.Seq == cell.ContentHash && cell.ContentHash == ComputeCellHash(cell))
	if existingCell.Seq != cell.Seq || existingCell.PrevHash != cell.PrevHash || existingCell.ParentID != cell.ParentID || existingCell.Kind != cell.Kind || !existingCell.Timestamp.Equal(cell.Timestamp) || !bytes.Equal(existingCell.Payload, cell.Payload) || !matchesCellRefs(existingCell.Deps, cell.Deps) || !matchesCellRefs(existingCell.Consumes, cell.Consumes) || existingCell.ContentHash != cell.ContentHash || !hashMatches {
		return fmt.Errorf("%w: active cell %s diverges from sealed cell at seq %s", ErrCorruptStore, cell.ID, cell.Seq)
	}
	return nil
}

func matchesCellRefs(leftRefs []Ref, rightRefs []Ref) bool {
	if len(leftRefs) != len(rightRefs) {
		return false
	}
	for index := range leftRefs {
		if leftRefs[index] != rightRefs[index] {
			return false
		}
	}
	return true
}

func rotateActiveSegmentAfterDuplicateLoad(db *DB, duplicateBytes int64, committedBytes int64) (int64, error) {
	trailingBytes := make([]byte, committedBytes-duplicateBytes)
	if len(trailingBytes) > 0 {
		if _, err := db.activeFile.ReadAt(trailingBytes, duplicateBytes); err != nil {
			return 0, fmt.Errorf("%w: read duplicate active segment tail: %w", ErrStoreIO, err)
		}
	}
	if err := db.activeFile.Close(); err != nil {
		return 0, fmt.Errorf("%w: close duplicate active segment: %w", ErrStoreIO, err)
	}
	db.activeFile = nil
	oldSegmentPath := filepath.Join(db.dir, "active", db.activeSegment)
	if err := os.Remove(oldSegmentPath); err != nil && !os.IsNotExist(err) {
		return 0, fmt.Errorf("%w: remove duplicate active segment: %w", ErrStoreIO, err)
	}
	nextSegmentName, err := newLevelSegmentName()
	if err != nil {
		return 0, err
	}
	db.activeSegment = nextSegmentName
	if err := openActiveFile(db); err != nil {
		return 0, err
	}
	if len(trailingBytes) > 0 {
		if _, err := db.activeFile.Write(trailingBytes); err != nil {
			return 0, fmt.Errorf("%w: write rotated active segment: %w", ErrStoreIO, err)
		}
		if err := db.activeFile.Sync(); err != nil {
			return 0, fmt.Errorf("%w: sync rotated active segment: %w", ErrStoreIO, err)
		}
	}
	return int64(len(trailingBytes)), nil
}

func writeSealedSegment(db *DB, segmentName string, sealedCells []*Cell, seqLo string, seqHi string) (string, error) {
	segmentsDir := filepath.Join(db.dir, "segments")
	segmentPath := filepath.Join(segmentsDir, segmentName)
	segmentFile, err := os.OpenFile(segmentPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("%w: create sealed segment: %w", ErrSealFailed, err)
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
			return "", fmt.Errorf("%w: write sealed segment: %w", ErrSealFailed, err)
		}
		if !db.disableHash {
			digest, err := decodeCellHashDigest(cell.ContentHash)
			if err != nil {
				segmentFile.Close()
				return "", fmt.Errorf("%w: decode cell hash for sealed segment: %w", ErrSealFailed, err)
			}
			digests = append(digests, digest)
		}
		totalBytes += int64(len(line))
	}
	root := ""
	if !db.disableHash {
		root = combineLeafDigests(digests)
	}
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
		return "", fmt.Errorf("%w: marshal segment trailer: %w", ErrMarshalFailed, err)
	}
	if _, err := bufferedWriter.Write(append(trailerLine, '\n')); err != nil {
		segmentFile.Close()
		return "", fmt.Errorf("%w: write segment trailer: %w", ErrSealFailed, err)
	}
	if err := bufferedWriter.Flush(); err != nil {
		segmentFile.Close()
		return "", fmt.Errorf("%w: flush sealed segment: %w", ErrSealFailed, err)
	}
	if err := segmentFile.Sync(); err != nil {
		segmentFile.Close()
		return "", fmt.Errorf("%w: sync sealed segment: %w", ErrSealFailed, err)
	}
	if err := segmentFile.Close(); err != nil {
		return "", fmt.Errorf("%w: close sealed segment: %w", ErrSealFailed, err)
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
	previousSegmentName := db.activeSegment
	activeDir := filepath.Join(db.dir, "active")
	if db.activeFile != nil {
		if err := db.activeFile.Close(); err != nil {
			db.activeFile = nil
			openActiveFile(db)
			return fmt.Errorf("%w: close sealed active segment: %w", ErrSealFailed, err)
		}
		db.activeFile = nil
	}
	if previousSegmentName != "" {
		previousPath := filepath.Join(activeDir, previousSegmentName)
		if err := os.Remove(previousPath); err != nil && !os.IsNotExist(err) {
			openActiveFile(db)
			return fmt.Errorf("%w: remove sealed active segment: %w", ErrSealFailed, err)
		}
	}
	nextSegmentName, err := newLevelSegmentName()
	if err != nil {
		openActiveFile(db)
		return err
	}
	db.activeSegment = nextSegmentName
	db.activeStartSeq = db.nextSeq
	if err := openActiveFile(db); err != nil {
		return err
	}
	return syncDirectoryPath(activeDir)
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
		return nil, fmt.Errorf("%w: marshal cell envelope: %w", ErrMarshalFailed, err)
	}
	const nullPayloadField = `"payload":null`
	fieldIndex := bytes.Index(rawEnvelope, []byte(nullPayloadField))
	if fieldIndex < 0 {
		return nil, fmt.Errorf("%w: marshal cell envelope: payload field missing", ErrMarshalFailed)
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
		var emptyDigest [32]byte
		blake3.DeriveKey(emptyDigest[:], segmentLeafContext, nil)
		return hex.EncodeToString(emptyDigest[:])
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

func decodeCellHashDigest(digestHex string) ([32]byte, error) {
	var digest [32]byte
	decodedDigest, err := hex.DecodeString(digestHex)
	if err != nil {
		return digest, fmt.Errorf("invalid cell hash digest %q: %w", digestHex, err)
	}
	if len(decodedDigest) != len(digest) {
		return digest, fmt.Errorf("invalid cell hash digest %q: want 32 bytes", digestHex)
	}
	copy(digest[:], decodedDigest)
	return digest, nil
}

func hashNodePair(left [32]byte, right [32]byte) [32]byte {
	var pairInput [64]byte
	copy(pairInput[:32], left[:])
	copy(pairInput[32:], right[:])
	var digest [32]byte
	blake3.DeriveKey(digest[:], segmentNodeContext, pairInput[:])
	return digest
}

func newLevelSegmentName() (string, error) {
	levelID, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("%w: mint level segment name: %w", ErrStoreIO, err)
	}
	return levelID.String() + ".jsonl", nil
}

func appendManifestEdit(db *DB, edit manifestEdit) error {
	editLine, err := json.Marshal(edit)
	if err != nil {
		return fmt.Errorf("%w: marshal manifest edit: %w", ErrMarshalFailed, err)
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
		return fmt.Errorf("%w: read manifest: %w", ErrStoreIO, readErr)
	}
	manifestFile, err := os.OpenFile(manifestPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("%w: open manifest: %w", ErrSealFailed, err)
	}
	defer manifestFile.Close()
	if _, err := manifestFile.Write(append(editLine, '\n')); err != nil {
		return fmt.Errorf("%w: write manifest edit: %w", ErrSealFailed, err)
	}
	if err := manifestFile.Sync(); err != nil {
		return fmt.Errorf("%w: sync manifest: %w", ErrSealFailed, err)
	}
	return nil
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
		if hasLegacyNumericManifestSeq(line) {
			return nil, 0, fmt.Errorf("%w: manifest uses the pre-format-%d sequence encoding; the store must be recreated in a new store", ErrKindGenesisMismatch, genesisFormat)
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

func hasLegacyNumericManifestSeq(line []byte) bool {
	var probe struct {
		SeqLo   json.RawMessage `json:"seqLo"`
		FromSeq json.RawMessage `json:"fromSeq"`
	}
	if json.Unmarshal(line, &probe) != nil {
		return false
	}
	for _, rawSeq := range []json.RawMessage{probe.SeqLo, probe.FromSeq} {
		if len(rawSeq) > 0 && (rawSeq[0] == '-' || (rawSeq[0] >= '0' && rawSeq[0] <= '9')) {
			return true
		}
	}
	return false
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

func writeFileSync(path string, content []byte) error {
	fileHandle, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("%w: create %s: %w", ErrStoreIO, filepath.Base(path), err)
	}
	if _, err := fileHandle.Write(content); err != nil {
		fileHandle.Close()
		return fmt.Errorf("%w: write %s: %w", ErrStoreIO, filepath.Base(path), err)
	}
	if err := fileHandle.Sync(); err != nil {
		fileHandle.Close()
		return fmt.Errorf("%w: sync %s: %w", ErrStoreIO, filepath.Base(path), err)
	}
	if err := fileHandle.Close(); err != nil {
		return fmt.Errorf("%w: close %s: %w", ErrStoreIO, filepath.Base(path), err)
	}
	return nil
}

func syncDirectoryPath(dir string) error {
	dirFile, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("%w: open directory %s: %w", ErrStoreIO, dir, err)
	}
	defer dirFile.Close()
	if err := dirFile.Sync(); err != nil {
		return fmt.Errorf("%w: sync directory %s: %w", ErrStoreIO, dir, err)
	}
	return nil
}
