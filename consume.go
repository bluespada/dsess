package dsess

import (
	"encoding/json"
	"fmt"
)

// Consume appends a consume cell under the current leaf that settles ref exactly once and marks the referenced cell dead, and returns the consume cell ref. The referenced cell stays in history. Consume returns an error for an empty ref, a ref that does not exist, an already consumed ref, a closed DB, or a durable write failure. A sealing failure after a durable commit returns the committed consume ref with a non-nil error.
func (db *DB) Consume(ref Ref) (Ref, error) {
	if ref == "" {
		return "", fmt.Errorf("%w: consume ref must not be empty", ErrInvalidInput)
	}
	payload, err := json.Marshal(consumePayload{Ref: string(ref)})
	if err != nil {
		return "", fmt.Errorf("%w: marshal consume payload: %w", ErrMarshalFailed, err)
	}
	refs, err := db.appendBatchInternal([]CellInput{{Kind: consumeKind, Payload: payload, Consumes: []Ref{ref}}}, true)
	if err != nil {
		if len(refs) > 0 {
			return refs[0], err
		}
		return "", err
	}
	return refs[0], nil
}
