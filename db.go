package dsess

import (
	"errors"
	"fmt"
	"os"
	"sync"
)

// Options carries the per-DB seal limits. A nil Options value and each zero field resolve to the defaults at open. Negative field values cause open to return an error.
type Options struct {
	SealCells int
	SealBytes int64
}

// DB is a cell store that holds cells in memory behind a mutex. Operations on a closed DB return an error.
type DB struct {
	mu        sync.Mutex
	durable   bool
	dir       string
	sealCells int
	sealBytes int64
	byID      map[string]*Cell
	children  map[string][]string
	order     []string
	leaf      string
	nextSeq   int64
	kinds     map[string]VerifyFunc
	consumed  map[string]bool
	closed    bool

	lockFile       *os.File
	activeFile     *os.File
	activeStartSeq int64
	activeBytes    int64
	prevSeal       string
	segments       []segmentRecord
	sealErr        error
	quarantined    []*Cell
	kvView         map[string]kvViewEntry
}

// VerifyFunc decides whether a candidate cell may be appended under a kind. A nil VerifyFunc accepts every candidate cell.
type VerifyFunc func(*Cell) error

const (
	defaultSealCells       = 2049
	defaultSealBytes int64 = 16 * 1024 * 1024
)

// Open returns a DB for dir with durable enabled and seal limits resolved from opts. Open creates the store directory when absent, holds the writer lock until Close, and returns an error for an empty dir or a second writable open.
func Open(dir string, opts *Options) (*DB, error) {
	if dir == "" {
		return nil, errors.New("dir must not be empty")
	}
	sealCells, sealBytes, err := resolveSealLimits(opts)
	if err != nil {
		return nil, err
	}
	db := createEmptyDB(true, dir, sealCells, sealBytes)
	if err := initializeDurableDB(db); err != nil {
		db.releaseStoreFiles()
		return nil, err
	}
	return db, nil
}

// OpenMemory returns an in-memory DB with durable disabled and seal limits resolved from opts. OpenMemory writes no files.
func OpenMemory(opts *Options) (*DB, error) {
	return createDB(false, "", opts)
}

// Close closes the DB. A durable DB syncs and closes its files and releases the writer lock. Close returns nil on every repeated call.
func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return nil
	}
	db.closed = true
	if db.durable {
		return db.closeDurableFiles()
	}
	db.byID = make(map[string]*Cell)
	db.children = make(map[string][]string)
	db.order = nil
	db.consumed = make(map[string]bool)
	db.leaf = ""
	db.nextSeq = 0
	db.kvView = make(map[string]kvViewEntry)
	return nil
}

// RegisterKind registers verify under name on the DB. RegisterKind returns an error for an empty name, a duplicate name, or a closed DB.
func (db *DB) RegisterKind(name string, verify VerifyFunc) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := requireOpenDB(db); err != nil {
		return err
	}
	if name == "" {
		return errors.New("kind name must not be empty")
	}
	if _, registered := db.kinds[name]; registered {
		return fmt.Errorf("kind %q is already registered", name)
	}
	db.kinds[name] = verify
	return nil
}

func createDB(durable bool, dir string, opts *Options) (*DB, error) {
	sealCells, sealBytes, err := resolveSealLimits(opts)
	if err != nil {
		return nil, err
	}
	db := createEmptyDB(durable, dir, sealCells, sealBytes)
	genesisCell, err := createGenesisCell(sealCells, sealBytes)
	if err != nil {
		return nil, err
	}
	indexCell(db, genesisCell)
	db.activeStartSeq = 0
	return db, nil
}

func createEmptyDB(durable bool, dir string, sealCells int, sealBytes int64) *DB {
	db := &DB{
		durable:   durable,
		dir:       dir,
		sealCells: sealCells,
		sealBytes: sealBytes,
		byID:      make(map[string]*Cell),
		children:  make(map[string][]string),
		kinds:     make(map[string]VerifyFunc),
		consumed:  make(map[string]bool),
		kvView:    make(map[string]kvViewEntry),
	}
	seedBuiltinKinds(db.kinds)
	return db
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
		if err := db.activeFile.Sync(); err != nil && closeErr == nil {
			closeErr = err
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
		return fmt.Errorf("close durable files: %w", closeErr)
	}
	db.quarantined = nil
	return nil
}

func resolveSealLimits(opts *Options) (int, int64, error) {
	sealCells := defaultSealCells
	sealBytes := defaultSealBytes
	if opts == nil {
		return sealCells, sealBytes, nil
	}
	if opts.SealCells < 0 {
		return 0, 0, fmt.Errorf("sealCells must not be negative: %d", opts.SealCells)
	}
	if opts.SealBytes < 0 {
		return 0, 0, fmt.Errorf("sealBytes must not be negative: %d", opts.SealBytes)
	}
	if opts.SealCells != 0 {
		sealCells = opts.SealCells
	}
	if opts.SealBytes != 0 {
		sealBytes = opts.SealBytes
	}
	return sealCells, sealBytes, nil
}

func seedBuiltinKinds(kinds map[string]VerifyFunc) {
	kinds[genesisKind] = nil
	kinds[kvSetKind] = nil
	kinds[kvDeleteKind] = nil
	kinds[positionKind] = nil
}

func requireOpenDB(db *DB) error {
	if db.closed {
		return errors.New("db is closed")
	}
	return nil
}
