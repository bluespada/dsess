# dsess

Dsess is a small embeddable Go library for keeping a history you can branch. It stores immutable JSON cells in an append-only tree, durable as plain JSONL files or in memory. Set writes a value, Get reads the current one, and Find searches what you have stored.

## Features

- **Branchable history** — every write appends under the current leaf. Rewind branches inside the current level; Fork starts a new level file at any leaf.
- **Typed contracts** — declare each kind's struct contract at open. The contract set is recorded in the genesis record and checked on every open, so a changed struct fails fast instead of corrupting reads.
- **Tamper-evident segments** — in the default hash mode cells carry BLAKE3 content hashes chained from a zero-hash genesis anchor, and sealed segments chain a Merkle digest trailer. Opening verifies the chain and every sealed segment.
- **Durable by default** — an acknowledged write is on disk first. Recovery keeps every acknowledged record and discards only the incomplete tail.
- **Exactly-once consume** — a result cell can settle its task cell once, and Consume marks a record dead for caller-run deletion and compaction.
- **Every record read.** `All` returns cloned cells in append order across branches and levels by default. `AllOptions.LeafPathOnly` restricts the walk to leaf ancestors, `IncludeConsumed` includes dead cells, and `Prefix` filters key-value cells by key. `All` replaced the narrower key-value-only `Iter` read.
- **Named errors** — failures match coarse sentinels in `failure.go` with `errors.Is`, including `ErrKindGenesisMismatch` for contract drift.
- **Simple API** — a handful of calls, plain JSON everywhere, and only two pinned dependencies (BLAKE3 and UUIDv7).

## Getting started

The library is used from your own module by importing `github.com/bluespada/dsess`. The single-writer lock uses flock on unix and LockFileEx on Windows, so the module builds for Linux, macOS, the BSDs, and Windows. Directory sync is not performed on Windows; after a power loss, recently created or renamed directory entries rely on NTFS journal replay while synced file contents stay durable. Only `ErrStoreIO` is stable across platforms when a second open is refused; errno values and message text differ.

## Usage

```go
db, err := dsess.Open("./sessions", nil)
if err != nil {
	panic(err)
}
defer db.Close()

ref, err := db.Set("todo:1", json.RawMessage(`{"title":"ship dsess","done":false}`))
if err != nil {
	panic(err)
}

value, ok, _ := db.Get("todo:1", dsess.GetOptions{})
fmt.Println(string(value), ok)

hits, _ := db.Find(dsess.FindQuery{Text: "ship"})
fmt.Println(len(hits))

db.Rewind(ref)            // branch inside the current level
db.ForkLeaf(nil)          // start a new level at the current leaf
db.Consume(ref)           // mark dead; default reads exclude it
db.Get("todo:1", dsess.GetOptions{IncludeConsumed: true})
```

OpenMemory takes the same calls and writes no files. Declare custom kinds in `Options.Contracts` before opening; see the examples and `go doc -all .` for the full API.

## Examples

- `go run ./examples/todo` — the quick-start shape with a custom kind.
- `go run ./examples/agent-session` — task/turn/result contracts for an AI agent session, with consume-as-delete and fork.
- `go run ./examples/pi-session` — imports a pi session JSONL file into typed contracts and prints the reconstructed current branch through `All`. With no argument it imports a built-in synthetic session. Pass a pi session file path to import that file instead. It stores pi message objects raw, maps other entry types to their named fields, and skips entries that do not fit the payload limit.
- `go run ./examples/concurrent-use` — caller-owned `sync.RWMutex` wrapper for safe multi-goroutine use.

## Benchmarks

Recorded numbers live in benchmarks/RESULTS.md. In the format v2 run, in-memory Get averaged 233 ns/op and a text Find 24.5 ms over a 10,000-cell fixture.

## Limits of this version

- One writer process at a time per store, enforced cross-platform by the file lock; no read-only viewer mode.
- On Windows, `0600` file modes do not restrict other local users; NTFS ACLs inherited from the parent directory govern store readability.
- Single-goroutine by contract: serialize calls yourself or confine each DB to one goroutine — see examples/concurrent-use.
- Payloads are capped per cell at 16 MiB by default (`Options.MaxPayloadBytes`); the resolved limit is recorded in the genesis record, and reopening with a different limit fails. Stores in the previous genesis format are rejected; create a new store.
- Sequence mode is an open option and is recorded in the genesis record. The default hash mode stores each cell sequence as its chained BLAKE3 digest string, with the genesis prev-hash link set to 64 zeros. `Options.DisableHash: true` selects numeric mode instead: sequences are decimal strings starting at `"0"` for genesis, no cell or segment hashes are computed, appends past the maximum int64 fail, and modified payload bytes are not detected by hash. Reopening a store in the other mode fails with `ErrKindGenesisMismatch`.
- Cells stay in memory indexes; sealed segments only grow, so compaction is caller-run into a fork or a new store.
- Pre-contract SHA-256 stores are rejected cleanly for recreation; there is no automatic migration.

## License

Dsess is released under the MIT License. See the LICENSE file for the full terms.
