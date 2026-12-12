# dsess

Dsess is a small embeddable Go library for keeping a history you can branch. It stores immutable JSON cells in an append-only tree, durable as plain JSONL files or in memory. Set writes a value, Get reads the current one, and Find searches what you have stored.

## Features

- Branchable history. Every write appends under the current leaf. Rewind branches inside the current level. Fork starts a new level file at any leaf.
- Typed contracts. You declare each kind's struct contract at open, and the store records the set in genesis and checks it on every open. Change a struct and the next open fails instead of corrupting reads later.
- Tamper-evident segments. Hash mode chains BLAKE3 content hashes from a zero-hash genesis anchor, and sealed segments chain a Merkle digest trailer. Opening verifies the chain and every sealed segment.
- Durable writes. An acknowledged write reaches disk first. Recovery keeps every acknowledged record and throws away only the incomplete tail.
- Exactly-once consume. A result cell settles its task cell once. Consume marks a record dead so callers can run deletion and compaction themselves.
- Every record read. `All` returns cloned cells in append order across branches and levels by default. `AllOptions.LeafPathOnly` restricts the walk to leaf ancestors. `IncludeConsumed` includes dead cells, and `Prefix` filters key-value cells by key. `All` took the place of the old `Iter` read, which stopped at key-value cells on the leaf path.
- Named errors. Failures match coarse sentinels in `failure.go` with `errors.Is`. Contract drift matches `ErrKindGenesisMismatch`.
- Lock-free inspection. `InspectStore(dir)` returns genesis facts and manifest edits for a durable store without taking the writer lock or creating files. Session pickers and audit tools can describe stores while a writer holds one open. `Inspect(dirs, onError)` inspects a whole folder list in parallel into index-aligned `Metadata` results with a per-index error handler. An open DB answers the same shape through its own `Inspect` method.
- Small API. A handful of calls, plain JSON everywhere, and only two pinned dependencies, BLAKE3 and UUIDv7.

## Getting started

Import `github.com/bluespada/dsess` from your own module. The writer lock uses flock on unix and LockFileEx on Windows, so the module builds for Linux, macOS, the BSDs, and Windows. Directory sync is not performed on Windows. After a power loss, recently created or renamed directory entries rely on NTFS journal replay while synced file contents stay durable. Only `ErrStoreIO` is stable across platforms when a second open is refused. Errno values and message text differ.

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

OpenMemory takes the same calls and writes no files. Declare custom kinds in `Options.Contracts` before you open a store. The examples and `go doc -all .` cover the full API.

## Examples

- `go run ./examples/todo` shows the quick-start shape with a custom kind.
- `go run ./examples/agent-session` runs task, turn, and result contracts for an AI agent session, with consume-as-delete and fork.
- `go run ./examples/pi-session` imports a pi session JSONL file into typed contracts and prints the reconstructed current branch through `All`. Run it with no argument for a built-in synthetic session, or pass a pi session file path to import that file instead. Pi message objects stay raw. Other entry types map to their named fields, and entries over the payload limit are skipped.
- `go run ./examples/concurrent-use` wraps a DB in a caller-owned `sync.RWMutex` for safe multi-goroutine use.

## Benchmarks

Recorded numbers live in benchmarks/RESULTS.md. In the format v2 run, in-memory Get averaged 233 ns/op and a text Find 24.5 ms over a 10,000-cell fixture.

## Limits of this version

- One writer process at a time per store, enforced cross-platform by the file lock. There is no read-only open mode for records, although `InspectStore` reads metadata without the lock.
- On Windows, `0600` file modes do not restrict other local users; NTFS ACLs inherited from the parent directory govern store readability.
- One goroutine at a time. Serialize calls yourself, or keep each DB on a single goroutine. The concurrent-use example shows one way to do that.
- Payloads are capped per cell at 16 MiB by default (`Options.MaxPayloadBytes`). The resolved limit is recorded in genesis, and reopening with a different limit fails. Stores in the previous genesis format are rejected. Create a new store instead.
- Sequence mode is an open option and is recorded in the genesis record. The default hash mode stores each cell sequence as its chained BLAKE3 digest string, with the genesis prev-hash link set to 64 zeros. `Options.DisableHash: true` selects numeric mode instead. Sequences are decimal strings starting at `"0"` for genesis. No cell or segment hashes are computed, appends past the maximum int64 fail, and modified payload bytes are not detected by hash. Reopening a store in the other mode fails with `ErrKindGenesisMismatch`.
- Cells stay in memory indexes and sealed segments only grow. Compaction is caller-run, into a fork or a new store.
- Pre-contract SHA-256 stores are rejected cleanly for recreation; there is no automatic migration.

## License

Dsess is released under the MIT License. See the LICENSE file for the full terms.
