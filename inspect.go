package dsess

import (
	"fmt"
	"sync"
)

// Metadata carries the genesis birth facts of a durable store. Format holds the genesis format era. SealCells and SealBytes hold the recorded seal limits. MaxPayloadBytes holds the recorded payload limit. DisableHash reports the recorded sequence mode, false for the BLAKE3 hash-chain sequence and true for the numeric decimal sequence. Contracts holds the genesis contract set in canonical order. Edits holds the manifest edits in manifest order.
type Metadata struct {
	Format          int
	SealCells       int
	SealBytes       int64
	MaxPayloadBytes int64
	DisableHash     bool
	Contracts       []ContractMetadata
	Edits           []ManifestEdit
}

// ContractMetadata carries one genesis contract name, version, and hash.
type ContractMetadata struct {
	Name    string
	Version int
	Hash    string
}

// ManifestEdit carries one manifest edit. Type holds snapshot, seal, or fork. Segment holds the segment file name for seal and fork edits. LevelID, FromRef, and FromSeq hold the fork source for fork edits and stay empty otherwise. SeqLo, SeqHi, Cells, Bytes, and MerkleRoot hold the sealed range facts for seal edits and stay at their zero values otherwise.
type ManifestEdit struct {
	Type       string
	Segment    string
	LevelID    string
	FromRef    string
	FromSeq    string
	SeqLo      string
	SeqHi      string
	Cells      int
	Bytes      int64
	MerkleRoot string
}

// InspectStore returns the Metadata recorded for the durable store at dir without taking the writer lock and without creating or modifying any store file. InspectStore succeeds while a writer holds the store open and ignores a torn final manifest line. Manifest seal facts return as recorded without comparison against sealed segment trailers. InspectStore returns an error for an empty dir, a missing or corrupt store, or an earlier-format store.
func InspectStore(dir string) (Metadata, error) {
	if dir == "" {
		return Metadata{}, fmt.Errorf("%w: dir must not be empty", ErrInvalidInput)
	}
	genesis, edits, err := readGenesisState(dir)
	if err != nil {
		return Metadata{}, err
	}
	return Metadata{
		Format:          genesis.Format,
		SealCells:       genesis.SealCells,
		SealBytes:       genesis.SealBytes,
		MaxPayloadBytes: genesis.MaxPayloadBytes,
		DisableHash:     genesis.DisableHash,
		Contracts:       buildMetadataContracts(genesis.Contracts),
		Edits:           buildMetadataEdits(edits),
	}, nil
}

const inspectMaxWorkers = 32

// Inspect returns the Metadata for each dir in dirs in input order. Inspections run in parallel across a bounded worker pool and write results at their input indexes. A failed inspection leaves the zero Metadata at its index. After all inspections finish, Inspect calls onError once per failed index in input order when onError is not nil. Inspect takes no writer locks and creates or modifies no store files.
func Inspect(dirs []string, onError func(index int, err error)) []Metadata {
	results := make([]Metadata, len(dirs))
	if len(dirs) == 0 {
		return results
	}
	inspectionErrs := make([]error, len(dirs))
	indexes := make(chan int)
	var workers sync.WaitGroup
	for workerIndex := 0; workerIndex < boundedInspectWorkers(len(dirs)); workerIndex++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range indexes {
				metadata, err := InspectStore(dirs[index])
				if err != nil {
					inspectionErrs[index] = err
					continue
				}
				results[index] = metadata
			}
		}()
	}
	for index := range dirs {
		indexes <- index
	}
	close(indexes)
	workers.Wait()
	if onError != nil {
		for index, err := range inspectionErrs {
			if err != nil {
				onError(index, err)
			}
		}
	}
	return results
}

func boundedInspectWorkers(dirCount int) int {
	if dirCount < inspectMaxWorkers {
		return dirCount
	}
	return inspectMaxWorkers
}

// Inspect returns the Metadata for db. A durable DB reads its store directory like InspectStore. An in-memory DB returns its genesis facts and genesis contracts with no edits. Inspect returns an error for a closed or nil DB.
func (db *DB) Inspect() (Metadata, error) {
	if err := requireOpenDB(db); err != nil {
		return Metadata{}, err
	}
	if db.durable {
		return InspectStore(db.dir)
	}
	return Metadata{
		Format:          genesisFormat,
		SealCells:       db.sealCells,
		SealBytes:       db.sealBytes,
		MaxPayloadBytes: db.maxPayloadBytes,
		DisableHash:     db.disableHash,
		Contracts:       buildMetadataContracts(genesisContractsForMetadata(db)),
		Edits:           buildMetadataEdits(nil),
	}, nil
}

func genesisContractsForMetadata(db *DB) []storedContract {
	for _, record := range db.forkHistory {
		if record.seq == 0 {
			return record.contracts
		}
	}
	return db.storedContracts
}

func buildMetadataContracts(storedContracts []storedContract) []ContractMetadata {
	contracts := make([]ContractMetadata, 0, len(storedContracts))
	for _, storedContractEntry := range storedContracts {
		contracts = append(contracts, ContractMetadata{Name: storedContractEntry.Name, Version: storedContractEntry.Version, Hash: storedContractEntry.Hash})
	}
	return contracts
}

func buildMetadataEdits(edits []manifestEdit) []ManifestEdit {
	metadataEdits := make([]ManifestEdit, 0, len(edits))
	for _, edit := range edits {
		metadataEdits = append(metadataEdits, ManifestEdit{
			Type:       edit.Type,
			Segment:    edit.Segment,
			LevelID:    edit.LevelID,
			FromRef:    edit.FromRef,
			FromSeq:    edit.FromSeq,
			SeqLo:      edit.SeqLo,
			SeqHi:      edit.SeqHi,
			Cells:      edit.Cells,
			Bytes:      edit.Bytes,
			MerkleRoot: edit.MerkleRoot,
		})
	}
	return metadataEdits
}
