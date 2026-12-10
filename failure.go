package dsess

import "errors"

// ErrDBClosed matches when an operation runs on a closed DB.
var ErrDBClosed = errors.New("db is closed")

// ErrInvalidInput matches when caller input violates a precondition.
var ErrInvalidInput = errors.New("invalid input")

// ErrAlreadyConsumed matches when a ref has already been consumed.
var ErrAlreadyConsumed = errors.New("already consumed")

// ErrKindNotRegistered matches when a kind has no registered contract.
var ErrKindNotRegistered = errors.New("kind not registered")

// ErrKindGenesisMismatch matches when supplied contracts differ from stored genesis contracts.
var ErrKindGenesisMismatch = errors.New("genesis contract mismatch")

// ErrPayloadLimitMismatch matches when a supplied payload limit differs from the limit recorded in genesis.
var ErrPayloadLimitMismatch = errors.New("payload limit mismatch")

// ErrVerifierRejected matches when a kind verifier rejects a candidate cell.
var ErrVerifierRejected = errors.New("verifier rejected")

// ErrCorruptStore matches when stored data fails structural or integrity validation.
var ErrCorruptStore = errors.New("corrupt store")

// ErrSealFailed matches when sealing a segment fails.
var ErrSealFailed = errors.New("seal failed")

// ErrStoreIO matches when a store file operation fails.
var ErrStoreIO = errors.New("store io")

// ErrMarshalFailed matches when marshaling a stored record fails.
var ErrMarshalFailed = errors.New("marshal failed")

// ErrMintCellID matches when minting a cell id fails.
var ErrMintCellID = errors.New("mint cell id")
