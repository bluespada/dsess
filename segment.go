package dsess

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type segmentRecord struct {
	file  string
	seqLo int64
	seqHi int64
	cells int
	root  string
}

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
	Gen        int    `json:"gen,omitempty"`
	Segment    string `json:"segment,omitempty"`
	SeqLo      int64  `json:"seqLo,omitempty"`
	SeqHi      int64  `json:"seqHi,omitempty"`
	Cells      int    `json:"cells,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	MerkleRoot string `json:"merkleRoot,omitempty"`
	Idx        string `json:"idx,omitempty"`
}

type indexLine struct {
	ID     string `json:"i"`
	Seq    int64  `json:"s"`
	Offset int64  `json:"o"`
	Length int64  `json:"l"`
}

type commitMarker struct {
	Type string   `json:"type"`
	IDs  []string `json:"ids"`
}

// SealActiveSegment seals the unsealed cells into one segment and writes its trailer line. A memory DB records the segment boundary without writing files. SealActiveSegment returns nil when no cell is unsealed.
func (db *DB) SealActiveSegment() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := requireOpenDB(db); err != nil {
		return err
	}
	db.sealErr = nil
	return sealActiveSegment(db)
}

func sealActiveSegment(db *DB) error {
	sealedCells := collectSealCells(db)
	if len(sealedCells) == 0 {
		return nil
	}
	lines := make([][]byte, 0, len(sealedCells))
	var totalBytes int64
	for _, cell := range sealedCells {
		line, err := marshalCellLineBytes(cell)
		if err != nil {
			return err
		}
		lines = append(lines, line)
		totalBytes += int64(len(line))
	}
	seqLo := sealedCells[0].Seq
	seqHi := sealedCells[len(sealedCells)-1].Seq
	segmentName := segmentFileName(seqLo)
	root := computeSegmentRoot(lines)
	trailer := segmentTrailer{
		Type:       "seal",
		Segment:    segmentName,
		SeqLo:      seqLo,
		SeqHi:      seqHi,
		Cells:      len(lines),
		Bytes:      totalBytes,
		MerkleRoot: root,
		PrevSeal:   db.prevSeal,
	}
	if db.durable {
		if err := writeSealedSegmentFiles(db, segmentName, lines, sealedCells, trailer); err != nil {
			return err
		}
		if err := rotateActiveSegmentFile(db); err != nil {
			return err
		}
	}
	db.segments = append(db.segments, segmentRecord{file: segmentName, seqLo: seqLo, seqHi: seqHi, cells: len(lines), root: root})
	db.prevSeal = root
	db.activeStartSeq = db.nextSeq
	db.activeBytes = 0
	return nil
}

func collectSealCells(db *DB) []*Cell {
	cellsBySeq := make(map[int64]*Cell)
	for _, cellID := range db.order {
		cell := db.byID[cellID]
		if cell != nil && cell.Seq >= db.activeStartSeq {
			cellsBySeq[cell.Seq] = cell
		}
	}
	for _, cell := range db.quarantined {
		if cell.Seq >= db.activeStartSeq {
			cellsBySeq[cell.Seq] = cell
		}
	}
	seqs := make([]int64, 0, len(cellsBySeq))
	for seq := range cellsBySeq {
		seqs = append(seqs, seq)
	}
	sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
	cells := make([]*Cell, 0, len(seqs))
	for _, seq := range seqs {
		cells = append(cells, cellsBySeq[seq])
	}
	return cells
}

func writeSealedSegmentFiles(db *DB, segmentName string, lines [][]byte, sealedCells []*Cell, trailer segmentTrailer) error {
	segmentsDir := filepath.Join(db.dir, "segments")
	if err := os.MkdirAll(segmentsDir, 0o755); err != nil {
		return fmt.Errorf("create segments directory: %w", err)
	}
	segmentPath := filepath.Join(segmentsDir, segmentName)
	var segmentBuffer bytes.Buffer
	for _, line := range lines {
		segmentBuffer.Write(line)
	}
	trailerLine, err := json.Marshal(trailer)
	if err != nil {
		return fmt.Errorf("marshal segment trailer: %w", err)
	}
	segmentBuffer.Write(trailerLine)
	segmentBuffer.WriteByte('\n')
	if err := writeFileSync(segmentPath, segmentBuffer.Bytes()); err != nil {
		return err
	}
	idxName := segmentName[:len(segmentName)-len(".jsonl")] + ".idx.jsonl"
	var idxBuffer bytes.Buffer
	var offset int64
	for index, cell := range sealedCells {
		entryLine, err := json.Marshal(indexLine{ID: cell.ID, Seq: cell.Seq, Offset: offset, Length: int64(len(lines[index]))})
		if err != nil {
			return fmt.Errorf("marshal index line: %w", err)
		}
		idxBuffer.Write(entryLine)
		idxBuffer.WriteByte('\n')
		offset += int64(len(lines[index]))
	}
	if err := writeFileSync(filepath.Join(segmentsDir, idxName), idxBuffer.Bytes()); err != nil {
		return err
	}
	if err := syncDirectoryPath(segmentsDir); err != nil {
		return err
	}
	edit := manifestEdit{Type: "seal", Segment: segmentName, SeqLo: trailer.SeqLo, SeqHi: trailer.SeqHi, Cells: trailer.Cells, Bytes: trailer.Bytes, MerkleRoot: trailer.MerkleRoot, Idx: idxName}
	if err := appendManifestEdit(db, edit); err != nil {
		return err
	}
	return nil
}

func rotateActiveSegmentFile(db *DB) error {
	previousPath := filepath.Join(db.dir, "active", segmentFileName(db.activeStartSeq))
	if db.activeFile != nil {
		if err := db.activeFile.Close(); err != nil {
			return fmt.Errorf("close sealed active segment: %w", err)
		}
		db.activeFile = nil
	}
	if err := os.Remove(previousPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove sealed active segment: %w", err)
	}
	db.activeStartSeq = db.nextSeq
	if err := openActiveFile(db); err != nil {
		return err
	}
	return syncDirectoryPath(filepath.Join(db.dir, "active"))
}

func marshalCellLineBytes(cell *Cell) ([]byte, error) {
	type cellLineEnvelope struct {
		ID          string `json:"id"`
		ParentID    string `json:"parentId"`
		Seq         int64  `json:"seq"`
		Timestamp   string `json:"timestamp"`
		Kind        string `json:"kind"`
		Deps        []Ref  `json:"deps,omitempty"`
		Consumes    []Ref  `json:"consumes,omitempty"`
		ContentHash string `json:"contentHash"`
	}
	envelope := cellLineEnvelope{
		ID:          cell.ID,
		ParentID:    cell.ParentID,
		Seq:         cell.Seq,
		Timestamp:   cell.Timestamp.Format("2006-01-02T15:04:05.999999999Z07:00"),
		Kind:        cell.Kind,
		Deps:        cell.Deps,
		Consumes:    cell.Consumes,
		ContentHash: cell.ContentHash,
	}
	rawEnvelope, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("marshal cell envelope: %w", err)
	}
	payload := cell.Payload
	if payload == nil {
		payload = json.RawMessage("null")
	}
	line := make([]byte, 0, len(rawEnvelope)+len(payload)+16)
	line = append(line, rawEnvelope[:len(rawEnvelope)-1]...)
	line = append(line, []byte(",\"payload\":")...)
	line = append(line, payload...)
	line = append(line, '}', '\n')
	return line, nil
}

func computeSegmentRoot(lines [][]byte) string {
	if len(lines) == 0 {
		emptyHash := sha256.Sum256(nil)
		return hex.EncodeToString(emptyHash[:])
	}
	digests := make([][32]byte, 0, len(lines))
	for _, line := range lines {
		digests = append(digests, hashLeafLine(line))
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

func hashLeafLine(line []byte) [32]byte {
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

func segmentFileName(seqLo int64) string {
	return fmt.Sprintf("seg-%020d.jsonl", seqLo)
}

func appendManifestEdit(db *DB, edit manifestEdit) error {
	editLine, err := json.Marshal(edit)
	if err != nil {
		return fmt.Errorf("marshal manifest edit: %w", err)
	}
	manifestPath := filepath.Join(db.dir, "MANIFEST-000001.jsonl")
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
