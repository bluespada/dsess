package dsess

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// IterOptions carries the prefix filter for Iter. An empty Prefix matches every kv cell.
type IterOptions struct {
	Prefix string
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
}

// Set appends a kv.set cell holding value under key as a child of the current leaf and returns its ref. Set returns an error for an empty key, an invalid JSON value, or a closed DB.
func (db *DB) Set(key string, value json.RawMessage) (Ref, error) {
	if key == "" {
		return "", errors.New("key must not be empty")
	}
	if len(value) == 0 {
		value = json.RawMessage("null")
	}
	payload, err := json.Marshal(kvSetPayload{Key: key, Value: value})
	if err != nil {
		return "", fmt.Errorf("marshal kv.set payload: %w", err)
	}
	return db.Append(kvSetKind, payload)
}

// Get returns the newest value set for key on the current leaf path. Get returns ok=false when no set cell for key sits on the path or a delete cell covers it. Get returns an error for a closed DB.
func (db *DB) Get(key string) (json.RawMessage, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := requireOpenDB(db); err != nil {
		return nil, false, err
	}
	entry, exists := db.kvView[key]
	if !exists || entry.deleted {
		return nil, false, nil
	}
	return copyPayloadBytes(entry.value), true, nil
}

func applyKVCellToView(db *DB, cell *Cell) {
	switch cell.Kind {
	case kvSetKind:
		var payload kvSetPayload
		if err := json.Unmarshal(cell.Payload, &payload); err != nil {
			return
		}
		db.kvView[payload.Key] = kvViewEntry{value: copyPayloadBytes(payload.Value)}
	case kvDeleteKind:
		var payload kvDeletePayload
		if err := json.Unmarshal(cell.Payload, &payload); err != nil {
			return
		}
		db.kvView[payload.Key] = kvViewEntry{deleted: true}
	}
}

func rebuildKVView(db *DB) {
	db.kvView = make(map[string]kvViewEntry)
	for _, cell := range leafPathCells(db) {
		applyKVCellToView(db, cell)
	}
}

// Delete appends a kv.delete tombstone cell for key under the current leaf and returns its ref. Delete returns an error for an empty key or a closed DB.
func (db *DB) Delete(key string) (Ref, error) {
	if key == "" {
		return "", errors.New("key must not be empty")
	}
	payload, err := json.Marshal(kvDeletePayload{Key: key})
	if err != nil {
		return "", fmt.Errorf("marshal kv.delete payload: %w", err)
	}
	return db.Append(kvDeleteKind, payload)
}

// Iter returns kv cells in ascending seq order restricted to opts.Prefix. Iter includes superseded sets and tombstones. Iter returns an error for a closed DB.
func (db *DB) Iter(opts IterOptions) ([]*Cell, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := requireOpenDB(db); err != nil {
		return nil, err
	}
	matchedCells := make([]*Cell, 0)
	for _, cellID := range db.order {
		cell := db.byID[cellID]
		if cell.Kind != kvSetKind && cell.Kind != kvDeleteKind {
			continue
		}
		key, err := readKVCellKey(cell)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(key, opts.Prefix) {
			matchedCells = append(matchedCells, cloneCell(cell))
		}
	}
	return matchedCells, nil
}

func readKVCellKey(cell *Cell) (string, error) {
	if cell.Kind == kvSetKind {
		var payload kvSetPayload
		if err := json.Unmarshal(cell.Payload, &payload); err != nil {
			return "", fmt.Errorf("parse kv.set cell %s: %w", cell.ID, err)
		}
		return payload.Key, nil
	}
	var payload kvDeletePayload
	if err := json.Unmarshal(cell.Payload, &payload); err != nil {
		return "", fmt.Errorf("parse kv.delete cell %s: %w", cell.ID, err)
	}
	return payload.Key, nil
}
