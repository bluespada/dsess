# dsess

Dsess is a small Go library for keeping a history you can branch. Each entry is an immutable JSON cell. Cells link into a tree, and you work with three calls. Set writes a value. Get reads the current one. Find searches what you have stored.

Most of the work happens in your process. There is no server to run. Open a directory if the history should survive a restart, or open memory if it can vanish when the process exits.

## Quick start

```go
db, err := dsess.Open("./todo", nil)
if err != nil {
	return err
}
defer db.Close()

firstRef, err := db.Set("todo:1", json.RawMessage(`{"title":"ship dsess","done":false}`))
if err != nil {
	return err
}
if _, err := db.Set("todo:2", json.RawMessage(`{"title":"write the readme","done":false}`)); err != nil {
	return err
}

value, ok, err := db.Get("todo:1")
if err != nil || !ok {
	return err
}
fmt.Println(string(value))

hits, err := db.Find(dsess.FindQuery{Text: "ship"})
if err != nil {
	return err
}
fmt.Println(len(hits))

if err := db.Rewind(firstRef); err != nil {
	return err
}
if _, err := db.Set("todo:1", json.RawMessage(`{"title":"ship dsess branch","done":true}`)); err != nil {
	return err
}
```

OpenMemory takes the same calls and writes no files. Use it in tests, or for a run whose history nobody needs afterwards.

You can also add your own cell kinds. RegisterKind takes a name and a verifier function. A verifier can reject a cell before anything is stored.

## How it works

Each new cell points at the current leaf, then becomes the leaf. Rewind moves the leaf back to an older cell and records the move. Cells written after a rewind form a sibling branch. Nothing is rewritten or deleted along the way.

Two more links join cells besides the parent. A deps entry names cells the new cell refers to, and each dep has to exist already. A consumes entry settles a cell exactly once, which suits a request cell waiting for its result. A second consume of the same ref fails.

Every cell carries a content hash over its envelope and its payload bytes, stored exactly as given. When a segment seals, a trailer line records a Merkle root over its cell lines, and the next segment points back at that root. Opening a store checks every sealed segment against its trailer and the MANIFEST before trusting it.

## On disk

A durable store is one directory. You will find CURRENT.json, one MANIFEST file, a segments directory, an active directory, and a LOCK file held open while the store is writable. Every record in those files is one JSON value per line.

We chose plain JSON for the files even though a binary format would be smaller. You can open a store in a text editor and see exactly what was written, and a suspect segment is easy to inspect with grep. The cost is larger files and slower parsing. For session-sized histories that trade is worth it.

A segment seals itself at 2049 payload cells or 16 MiB, whichever comes first. SealActiveSegment does it on demand. Both limits live on Options if your workload wants different ones.

One writer at a time. A second open of the same directory fails until the first DB closes.

## Semantics worth knowing

Get follows the current branch. It returns the newest set for a key on the path from the genesis cell to the leaf, or nothing if a delete covers it. Rewind past a delete and the older value shows again on that branch.

Find searches the current leaf path by default. Text queries rank with BM25. A prefix-only query returns the latest live cell for each matching key. Iter is the odd one out. It walks the whole store in seq order and returns superseded sets and tombstones too.

Callers get copies. Mutating a payload that Get or Find handed back does not touch the stored cell.

Calls on a DB run on the caller's goroutine and are not safe for concurrent use. If your program is concurrent, serialize access to a DB yourself or confine each DB to one goroutine, including Close. The writer lock still keeps a second process from opening the same directory.

## API

- Open and OpenMemory construct a DB.
- Append and AppendBatch write generic cells under registered kinds.
- Set, Get, and Delete handle JSON values by key.
- Find and Iter query what is stored.
- Rewind moves the leaf. SealActiveSegment seals the active segment. Close releases the store.
- RegisterKind adds a custom kind. ComputeCellHash hashes a cell.

The types are DB, Options, Cell, CellInput, Ref, VerifyFunc, FindQuery, Hit, and IterOptions.

## Examples and benchmarks

The todo example under examples/ runs the same shape as the quick start, with a custom kind included.

```
go run ./examples/todo
```

Benchmarks live under benchmarks/, with recorded numbers in benchmarks/RESULTS.md. On the machine that recorded them, Get averaged 108 ns/op over a 10,000-cell fixture, and a text Find averaged 22.4 ms. Your numbers will differ. The shape of the work is what matters.

Integration tests live under test/ and drive only the public API. One of them starts a child process, kills it with SIGKILL after a write, and checks the value after reopening the store.

## Limits of this version

- Linux only, because the writer lock uses flock.
- One writer process at a time. There is no read-only viewer mode.
- Cells stay in memory indexes. A store with millions of cells wants a lazy-loading design that this version does not have.
- Sealed segments only grow. Merging old segments and dropping a settled prefix are later work.
- There is no importer for session files from other systems yet.

## Project documents

- Requirements and status live in specs/prd/001-dsess-minimal-library.md.
- The task graph is specs/tasks/T01-dsess-minimal-library.yml.
- Naming and status conventions are in specs/SPECS.md.
- Release gate results are recorded in AUDIT.md.
