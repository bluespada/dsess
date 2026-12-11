package dsess

import (
	"fmt"
	"os"
)

// Options carries the per-DB seal limits, payload limit, declared kind contracts, and sequence mode. A nil Options value and each zero limit field resolve to the defaults at open. Negative limit field values and invalid contracts cause open to return an error. DisableHash false selects the BLAKE3 hash-chain sequence with the zero-hash genesis anchor and segment Merkle roots. DisableHash true selects the numeric decimal sequence from genesis position 0 with no cell or segment hashing and no tamper detection by hash.
type Options struct {
	SealCells       int
	SealBytes       int64
	MaxPayloadBytes int64
	DisableHash     bool
	Contracts       []Contract
}

// DB is a cell store that holds cells in memory. DB is not safe for concurrent use: the caller serializes calls on a DB or confines a DB to one goroutine, including Close. Operations on a closed or nil DB return an error.
type DB struct {
	durable         bool
	dir             string
	sealCells       int
	sealBytes       int64
	maxPayloadBytes int64
	disableHash     bool
	tipHash         string
	byID            map[string]*Cell
	posByID         map[string]uint64
	order           []string
	leaf            string
	nextSeq         uint64
	contracts       map[string]runtimeContract
	storedContracts []storedContract
	forkHistory     []forkHistoryRecord
	consumed        map[string]bool
	closed          bool

	lockFile       *os.File
	activeFile     *os.File
	activeSegment  string
	activeStartSeq uint64
	activeBytes    int64
	prevSeal       string
	sealErr        error
	quarantined    []*Cell
	kvView         map[string]kvViewEntry
	kvCache        map[*Cell]kvParsedCell
	dirtyActive    bool
	sealedSegments map[string]bool
	seenIDs        map[string]bool
}

// VerifyFunc decides whether a candidate cell may be appended under a kind. The function receives a copy of the candidate cell. A nil VerifyFunc accepts every candidate cell.
type VerifyFunc func(*Cell) error

const (
	defaultSealCells             = 2049
	defaultSealBytes       int64 = 16 * 1024 * 1024
	defaultMaxPayloadBytes int64 = 16 * 1024 * 1024
)

// Open returns a DB for dir with durable enabled and seal and payload limits resolved from opts. Open canonicalizes the contracts declared in opts before constructing the DB. Open creates the store directory when absent, holds the writer lock until Close, and returns an error for an empty dir, invalid contracts, a payload limit differing from the genesis recorded limit, a hash mode differing from the genesis recorded mode, or a second writable open.
func Open(dir string, opts *Options) (*DB, error) {
	if dir == "" {
		return nil, fmt.Errorf("%w: dir must not be empty", ErrInvalidInput)
	}
	sealCells, sealBytes, maxPayloadBytes, err := resolveOpenLimits(opts)
	if err != nil {
		return nil, err
	}
	contractSet, err := canonicalizeContracts(extractDeclaredContracts(opts))
	if err != nil {
		return nil, err
	}
	db := createEmptyDB(true, dir, sealCells, sealBytes, maxPayloadBytes, extractHashDisabled(opts), contractSet)
	if err := initializeDurableDB(db); err != nil {
		db.releaseStoreFiles()
		return nil, err
	}
	return db, nil
}

// OpenMemory returns an in-memory DB with durable disabled and seal and payload limits resolved from opts. OpenMemory canonicalizes the contracts declared in opts before constructing the DB. OpenMemory writes no files.
func OpenMemory(opts *Options) (*DB, error) {
	sealCells, sealBytes, maxPayloadBytes, err := resolveOpenLimits(opts)
	if err != nil {
		return nil, err
	}
	contractSet, err := canonicalizeContracts(extractDeclaredContracts(opts))
	if err != nil {
		return nil, err
	}
	db := createEmptyDB(false, "", sealCells, sealBytes, maxPayloadBytes, extractHashDisabled(opts), contractSet)
	genesisCell, err := createGenesisCell(sealCells, sealBytes, maxPayloadBytes, contractSet.stored, db.disableHash)
	if err != nil {
		return nil, err
	}
	indexCellAndAdvanceLeaf(db, genesisCell, 0)
	return db, nil
}

// Close closes the DB. A durable DB syncs and closes its files and releases the writer lock. Close returns nil on every repeated call.
func (db *DB) Close() error {
	if db == nil {
		return ErrDBClosed
	}
	if db.closed {
		return nil
	}
	db.closed = true
	if db.durable {
		return db.closeDurableFiles()
	}
	return nil
}

func createEmptyDB(durable bool, dir string, sealCells int, sealBytes int64, maxPayloadBytes int64, disableHash bool, contractSet canonicalContractSet) *DB {
	runtimeContracts := contractSet.runtime
	if runtimeContracts == nil {
		runtimeContracts = make(map[string]runtimeContract)
	}
	tipHash := ""
	prevSeal := ""
	if !disableHash {
		tipHash = zeroSeqHash
		prevSeal = zeroSeqHash
	}
	db := &DB{
		durable:         durable,
		dir:             dir,
		sealCells:       sealCells,
		sealBytes:       sealBytes,
		maxPayloadBytes: maxPayloadBytes,
		disableHash:     disableHash,
		tipHash:         tipHash,
		byID:            make(map[string]*Cell),
		posByID:         make(map[string]uint64),
		contracts:       runtimeContracts,
		storedContracts: contractSet.stored,
		forkHistory:     []forkHistoryRecord{{seq: 0, contracts: copyStoredContracts(contractSet.stored)}},
		consumed:        make(map[string]bool),
		kvView:          make(map[string]kvViewEntry),
		kvCache:         make(map[*Cell]kvParsedCell),
		sealedSegments:  make(map[string]bool),
		prevSeal:        prevSeal,
		seenIDs:         make(map[string]bool),
	}
	return db
}

func extractDeclaredContracts(opts *Options) []Contract {
	if opts == nil {
		return nil
	}
	return opts.Contracts
}

func extractHashDisabled(opts *Options) bool {
	if opts == nil {
		return false
	}
	return opts.DisableHash
}

func (db *DB) releaseStoreFiles() {
	if db.activeFile != nil {
		db.activeFile.Close()
		db.activeFile = nil
	}
	if db.lockFile != nil {
		db.lockFile.Close()
		db.lockFile = nil
	}
}

func (db *DB) closeDurableFiles() error {
	var closeErr error
	if db.activeFile != nil {
		if db.dirtyActive {
			if err := db.activeFile.Sync(); err != nil && closeErr == nil {
				closeErr = err
			}
			db.dirtyActive = false
		}
		if err := db.activeFile.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
		db.activeFile = nil
	}
	if db.lockFile != nil {
		if err := db.lockFile.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
		db.lockFile = nil
	}
	if closeErr != nil {
		return fmt.Errorf("%w: close durable files: %w", ErrStoreIO, closeErr)
	}
	db.quarantined = nil
	db.kvCache = nil
	return nil
}

func resolveOpenLimits(opts *Options) (int, int64, int64, error) {
	sealCells := defaultSealCells
	sealBytes := defaultSealBytes
	maxPayloadBytes := defaultMaxPayloadBytes
	if opts == nil {
		return sealCells, sealBytes, maxPayloadBytes, nil
	}
	if opts.SealCells < 0 {
		return 0, 0, 0, fmt.Errorf("%w: sealCells must not be negative: %d", ErrInvalidInput, opts.SealCells)
	}
	if opts.SealBytes < 0 {
		return 0, 0, 0, fmt.Errorf("%w: sealBytes must not be negative: %d", ErrInvalidInput, opts.SealBytes)
	}
	if opts.MaxPayloadBytes < 0 {
		return 0, 0, 0, fmt.Errorf("%w: maxPayloadBytes must not be negative: %d", ErrInvalidInput, opts.MaxPayloadBytes)
	}
	if opts.SealCells != 0 {
		sealCells = opts.SealCells
	}
	if opts.SealBytes != 0 {
		sealBytes = opts.SealBytes
	}
	if opts.MaxPayloadBytes != 0 {
		maxPayloadBytes = opts.MaxPayloadBytes
	}
	return sealCells, sealBytes, maxPayloadBytes, nil
}

func requireOpenDB(db *DB) error {
	if db == nil || db.closed {
		return ErrDBClosed
	}
	return nil
}
