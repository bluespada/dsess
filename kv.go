package dsess

import (
	"encoding/json"
	"fmt"
	"strings"
)

// AllOptions carries the scope filters for All. Prefix restricts results to kv cells whose key carries the prefix, and an empty Prefix returns every kind in scope. IncludeConsumed includes consumed cells, and the zero value excludes consumed cells. LeafPathOnly restricts results to ancestors of the current leaf, and the zero value returns every indexed cell in append order across branches and levels.
type AllOptions struct {
	Prefix          string
	IncludeConsumed bool
	LeafPathOnly    bool
}

// GetOptions carries the read options for Get. IncludeConsumed includes consumed kv cells in resolution; the zero value excludes consumed kv cells.
type GetOptions struct {
	IncludeConsumed bool
}

type kvSetPayload struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

type kvDeletePayload struct {
	Key string `json:"key"`
}

type kvViewEntry struct {
	value   json.RawMessage
	deleted bool
	cellID  string
}

type kvParsedCell struct {
	key     string
	value   json.RawMessage
	deleted bool
}

// Set appends a kv.set cell holding value under key as a child of the current leaf and returns its ref. Set returns an error for an empty key, an invalid JSON value, a closed DB, or a sealing failure after a durable commit.
func (db *DB) Set(key string, value json.RawMessage) (Ref, error) {
	if err := requireOpenDB(db); err != nil {
		return "", err
	}
	if key == "" {
		return "", fmt.Errorf("%w: key must not be empty", ErrInvalidInput)
	}
	if len(value) == 0 {
		value = json.RawMessage("null")
	}
	if !json.Valid(value) {
		return "", fmt.Errorf("%w: value is not valid JSON", ErrInvalidInput)
	}
	payload, err := json.Marshal(kvSetPayload{Key: key, Value: value})
	if err != nil {
		return "", fmt.Errorf("%w: marshal kv.set payload: %w", ErrMarshalFailed, err)
	}
	return db.appendOneInternal(kvSetKind, payload)
}

// Get returns the newest value set for key on the current leaf path. Get skips consumed kv cells unless opts.IncludeConsumed is true. Get returns ok=false when resolution finds no set cell for key or a delete cell covers it. Get returns an error for a closed DB.
func (db *DB) Get(key string, opts GetOptions) (json.RawMessage, bool, error) {
	if err := requireOpenDB(db); err != nil {
		return nil, false, err
	}
	entry, exists := db.kvView[key]
	if !exists {
		return nil, false, nil
	}
	if opts.IncludeConsumed || !db.consumed[entry.cellID] {
		if entry.deleted {
			return nil, false, nil
		}
		return copyPayloadBytes(entry.value), true, nil
	}
	value, ok := findUnconsumedKVValue(db, key)
	return value, ok, nil
}

func findUnconsumedKVValue(db *DB, key string) (json.RawMessage, bool) {
	pathCells := collectLeafPathCells(db)
	for index := len(pathCells) - 1; index >= 0; index-- {
		cell := pathCells[index]
		if db.consumed[cell.ID] {
			continue
		}
		if cell.Kind != kvSetKind && cell.Kind != kvDeleteKind {
			continue
		}
		parsedCell, err := parseKVCell(db, cell)
		if err != nil || parsedCell.key != key {
			continue
		}
		if parsedCell.deleted {
			return nil, false
		}
		return copyPayloadBytes(parsedCell.value), true
	}
	return nil, false
}

func applyKVCellToView(db *DB, cell *Cell) {
	if db.kvCache == nil {
		db.kvCache = make(map[*Cell]kvParsedCell)
	}
	if db.kvView == nil {
		db.kvView = make(map[string]kvViewEntry)
	}
	parsedCell, err := parseKVCell(db, cell)
	if err != nil {
		return
	}
	db.kvCache[cell] = parsedCell
	db.kvView[parsedCell.key] = kvViewEntry{value: parsedCell.value, deleted: parsedCell.deleted, cellID: cell.ID}
}

func parseKVCell(db *DB, cell *Cell) (kvParsedCell, error) {
	if cachedCell, exists := db.kvCache[cell]; exists {
		return cachedCell, nil
	}
	var parsedCell kvParsedCell
	switch cell.Kind {
	case kvSetKind:
		var payload kvSetPayload
		if err := json.Unmarshal(cell.Payload, &payload); err != nil {
			return kvParsedCell{}, fmt.Errorf("%w: parse kv.set cell %s: %w", ErrCorruptStore, cell.ID, err)
		}
		parsedCell = kvParsedCell{key: payload.Key, value: payload.Value}
	case kvDeleteKind:
		var payload kvDeletePayload
		if err := json.Unmarshal(cell.Payload, &payload); err != nil {
			return kvParsedCell{}, fmt.Errorf("%w: parse kv.delete cell %s: %w", ErrCorruptStore, cell.ID, err)
		}
		parsedCell = kvParsedCell{key: payload.Key, deleted: true}
	default:
		return kvParsedCell{}, fmt.Errorf("%w: parse kv cell %s: kind %q is not a kv kind", ErrCorruptStore, cell.ID, cell.Kind)
	}
	return parsedCell, nil
}

func rebuildKVView(db *DB) {
	clear(db.kvView)
	for _, cell := range collectLeafPathCells(db) {
		applyKVCellToView(db, cell)
	}
}

// Delete appends a kv.delete tombstone cell for key under the current leaf and returns its ref. Delete returns an error for an empty key, a closed DB, or a sealing failure after a durable commit.
func (db *DB) Delete(key string) (Ref, error) {
	if err := requireOpenDB(db); err != nil {
		return "", err
	}
	if key == "" {
		return "", fmt.Errorf("%w: key must not be empty", ErrInvalidInput)
	}
	payload, err := json.Marshal(kvDeletePayload{Key: key})
	if err != nil {
		return "", fmt.Errorf("%w: marshal kv.delete payload: %w", ErrMarshalFailed, err)
	}
	return db.appendOneInternal(kvDeleteKind, payload)
}

// All returns cloned cells in ascending append order. All returns every indexed cell across branches and levels unless opts.LeafPathOnly restricts results to ancestors of the current leaf. All excludes consumed cells unless opts.IncludeConsumed is true. A non-empty opts.Prefix restricts results to kv cells whose key carries the prefix and skips kv cells whose payloads do not parse. All returns an error for a closed DB.
func (db *DB) All(opts AllOptions) ([]*Cell, error) {
	if err := requireOpenDB(db); err != nil {
		return nil, err
	}
	sourceCells := collectAllCellsInOrder(db, opts.LeafPathOnly)
	matchedCells := make([]*Cell, 0, len(sourceCells))
	for _, cell := range sourceCells {
		if !opts.IncludeConsumed && db.consumed[cell.ID] {
			continue
		}
		if opts.Prefix != "" && !matchesKVKeyPrefix(db, cell, opts.Prefix) {
			continue
		}
		matchedCells = append(matchedCells, cloneCell(cell))
	}
	return matchedCells, nil
}

func collectAllCellsInOrder(db *DB, leafPathOnly bool) []*Cell {
	if leafPathOnly {
		return collectLeafPathCells(db)
	}
	sourceCells := make([]*Cell, 0, len(db.order))
	for _, cellID := range db.order {
		if cell := db.byID[cellID]; cell != nil {
			sourceCells = append(sourceCells, cell)
		}
	}
	return sourceCells
}

func matchesKVKeyPrefix(db *DB, cell *Cell, prefix string) bool {
	if cell.Kind != kvSetKind && cell.Kind != kvDeleteKind {
		return false
	}
	key, err := readKVCellKey(db, cell)
	return err == nil && strings.HasPrefix(key, prefix)
}

func readKVCellKey(db *DB, cell *Cell) (string, error) {
	parsedCell, err := parseKVCell(db, cell)
	if err != nil {
		return "", err
	}
	return parsedCell.key, nil
}
