# Release audit

Recorded 2026-12-10 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, for PRD 002 format v2 release.

- Module dependencies: `go list -m all` prints exactly these three lines, and `go.mod` requires only the two pinned external modules (NFR-001):
  - `github.com/bluespada/dsess`
  - `github.com/google/uuid v1.6.0`
  - `lukechampine.com/blake3 v1.0.0`
- JSON record audit: `TestIntegrationPersistedLinesParseAsJSON_NFR002` in `test/` opens a durable store, seals it, appends after sealing, closes it, then parses every persisted `.jsonl` line and `CURRENT.json` from disk.
- Exported API count: 39 top-level declarations from `go doc -all .` (types, functions, methods, and error sentinels; struct fields are not separate declarations), at most 40 (NFR-002).
- Source file sizes: by `wc -l *.go` at the repository root the largest file is 593 lines (`fork_mutant_test.go`), and no source file exceeds 600 lines (NFR-004). The largest non-test file is 575 lines (`load.go`).
- Test suite timing: `go test -count=1 ./...` passes with 0.710s wall time measured on the audit host.
- Kill recovery: `TestIntegrationKillAndReopen_FR009` in `test/` writes from a child process, kills it with SIGKILL after the acknowledged Set, and verifies the value after reopen.
- Benchmarks: recorded in `benchmarks/RESULTS.md` from an actual run of `go test -run '^$' -bench . -benchmem -benchtime=100x ./benchmarks/` on the audit host, with that bounded 100x setting stated in the results file. In that run in-memory Get averaged 233.0 ns/op and text Find averaged 24.5 ms/op over the 10,000-cell fixture, meeting the NFR-005 targets of 100 microseconds and 50 milliseconds.
- Examples: `go run ./examples/todo`, `go run ./examples/agent-session`, and `go run ./examples/concurrent-use` all exit zero.
- Formatting and vet: `gofmt -l .` prints nothing and `go vet ./...` passes.

## PRD 003 payload limit addendum

Recorded 2026-12-10 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, after implementing PRD 003 (configurable payload size limit):

- Module dependencies unchanged: `go list -m all` prints the main module plus exactly `github.com/google/uuid v1.6.0` and `lukechampine.com/blake3 v1.0.0`.
- Exported API count: 40 top-level declarations from `go doc -all .` (`ErrPayloadLimitMismatch` added in `failure.go`; `Options.MaxPayloadBytes` is a struct field and does not count), at most 40 (PRD 003 NFR-001).
- Genesis payload (format 3) records the resolved `maxPayloadBytes` (16777216 when unset); reopening a recorded store with a different limit fails with `ErrPayloadLimitMismatch` before recovery writes, and a previous-format (2) genesis fails open with `ErrKindGenesisMismatch`.
- Source file sizes: the largest root file is 597 lines (`load.go`); no source file exceeds 600 lines (PRD 003 NFR-002).
- Verification: `gofmt -l .` prints nothing, `go vet ./...` passes, `go test -count=1 ./...` passes, and `go test -race ./...` passes.
- Benchmarks: `go test -run '^$' -bench 'Benchmark(GetMemory_FR034|FindTextMemory_FR034)$' -benchmem -benchtime=100x ./benchmarks/` on the audit host measured in-memory Get at 393.3 ns/op and text Find at 35.37 ms/op over the 10,000-cell fixture, meeting the PRD 003 NFR-003 targets of 100 microseconds and 50 milliseconds.
- Examples: `go run ./examples/todo`, `go run ./examples/agent-session`, and `go run ./examples/concurrent-use` all exit zero.

## PRD 004 optional hash sequence addendum

Recorded 2026-12-11 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, after implementing PRD 004 (optional hash sequence):

- Module dependencies unchanged: `go list -m all` prints the main module plus exactly `github.com/google/uuid v1.6.0` and `lukechampine.com/blake3 v1.0.0`.
- Exported API count: 40 top-level declarations from `go doc -all .` (`Options.DisableHash` and `Cell.PrevHash` are struct fields and do not count; no new sentinel was added), at most 40 (PRD 004 NFR-001).
- Genesis payload (format 4) records the sequence mode (`disableHash`, absent in hash mode); reopening a recorded store in the other mode fails with `ErrKindGenesisMismatch` before recovery writes, and an earlier-format genesis fails open with `ErrKindGenesisMismatch`.
- Sequence strings: numeric mode stores decimal positions (`"0"` for genesis) with empty hash fields and empty segment hash fields. Hash mode stores the chained BLAKE3 digest as the sequence, links each cell to the previous sequence with the zero hash at genesis, and seals Merkle roots over the cell hashes.
- Source file sizes: the largest root file is 594 lines (`db_test.go`); no source file exceeds 600 lines (PRD 004 NFR-002). The largest non-test file is 570 lines (`load.go`).
- Verification: `gofmt -l .` prints nothing, `go vet ./...` passes, `go test -count=1 ./...` passes, and `go test -race ./...` passes.
- Benchmarks: `go test -run '^$' -bench 'Benchmark(GetMemory_FR034|FindTextMemory_FR034)$' -benchmem -benchtime=100x ./benchmarks/` on the audit host measured in-memory Get at 274.6 ns/op and text Find at 33.70 ms/op over the 10,000-cell fixture, meeting the PRD 004 NFR-003 targets of 100 microseconds and 50 milliseconds.
- Examples: `go run ./examples/todo`, `go run ./examples/agent-session`, and `go run ./examples/concurrent-use` all exit zero.

## PRD 005 all records read addendum

Recorded 2026-12-11 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, after implementing PRD 005 (all records read):

- Module dependencies unchanged: `go list -m all` prints the main module plus exactly `github.com/google/uuid v1.6.0` and `lukechampine.com/blake3 v1.0.0`.
- Exported API count: 40 top-level declarations from `go doc -all .` (`All` and `AllOptions` replaced `Iter` and `IterOptions` one for one; no `Iter` declaration remains), at most 40 (PRD 005 NFR-001).
- Read scope: `All` returns cloned indexed cells in append order across branches and levels by default, excludes consumed cells unless `IncludeConsumed` is set, restricts to leaf ancestors with `LeafPathOnly`, and restricts to parseable key-value cells by key prefix with `Prefix`.
- Source file sizes: the largest root file is 594 lines (`db_test.go`); no source file exceeds 600 lines (PRD 005 NFR-002). The largest non-test file is 570 lines (`load.go`).
- Verification: `gofmt -l .` prints nothing, `go vet ./...` passes, `go test -count=1 ./...` passes, and `go test -race ./...` passes.
- Benchmarks: `go test -run '^$' -bench 'Benchmark(GetMemory_FR034|FindTextMemory_FR034)$' -benchmem -benchtime=100x ./benchmarks/` on the audit host measured in-memory Get at 314.1 ns/op and text Find at 33.77 ms/op over the 10,000-cell fixture, meeting the PRD 005 NFR-003 targets of 100 microseconds and 50 milliseconds. The renamed `BenchmarkAllMemory_FR034` ran at 1x and kept its 10,000-cell count assertion green.
- Examples: `go run ./examples/todo`, `go run ./examples/agent-session`, and `go run ./examples/concurrent-use` all exit zero.

## PRD 006 pi session example addendum

Recorded 2026-12-11 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, after implementing PRD 006 (pi session example):

- Module dependencies and exported API count unchanged: `go list -m all` prints the main module plus exactly `github.com/google/uuid v1.6.0` and `lukechampine.com/blake3 v1.0.0`, and `go doc -all .` still counts 40 top-level declarations (PRD 006 NFR-001). The example uses only public API symbols.
- Example shape: `examples/pi-session` (462 lines, under the 600-line cap in PRD 006 NFR-002) declares one contract per documented pi entry type, imports entries in file order following pi parent links with rewinds, and prints imported and skipped counts, the leaf-path branch, total records, and a find count after reopen. Entry types and key shapes were checked against the pi upstream session format documentation and local session files without copying session content.
- Verification: `gofmt -l .` prints nothing, `go vet ./...` passes, and `go test -count=1 ./...` passes.
- Examples: `go run ./examples/pi-session` exits zero on the built-in synthetic session (10 imported, 0 skipped, 12 total records including dsess genesis and one rewind). `go run ./examples/pi-session <hand-written pi-format file>` exits zero with the unknown entry type counted skipped (5 imported, 1 skipped). Extra arguments fail with a usage error. The three earlier examples still exit zero.

## Post-review fixes addendum

Recorded 2026-12-11 after two review subagents examined the PRD 004 to 006 changes. The full review report is in `specs/code-review/dsess-hash-sequence-all-pi-2026-12-11.md`.

- Genuine format-3 stores (numeric seq cell lines and numeric manifest seqLo/fromSeq fields) now fail open with `ErrKindGenesisMismatch` through genesis-cell format probing in `genesis.go` and a legacy manifest sequence probe in `segment.go`, pinned by on-disk format-3 active and sealed store tests in `legacy_format_test.go` (PRD 004 FR-005).
- Internal append positions are `uint64` (`nextSeq`, `posByID`, `activeStartSeq`, fork history), so the position after a max-int64 cell no longer wraps. Numeric mode still rejects appends past the ceiling, including seal idempotence at the ceiling, and hash-mode appends past the internal ceiling keep monotonic positions through seal and reopen.
- Quarantined orphan cells no longer apply their consumes effects on load. They still occupy chain position and tip hash, and stay excluded from indexed records.
- Numeric-mode loading now skips the seal-chain prev-seal comparison as PRD 004 FR-011 states, pinned by a tampered-prev-seal reopen test. The dead `hashSealedCellLine` helper and its test were removed and replaced with a golden Merkle root vector over fixed leaf digests plus a second-seal prev-seal chaining test.
- Coverage added for numeric load rejections, durable numeric fork with replacement contracts and reopen, hash-mode fork prev-hash chaining, non-leaf `IncludeConsumed` with returned-cell clone isolation, orphan segment files in genesis validation, and the malformed-cell fixture now indexes through the production helper. The pi-session importer now skips entries the payload limit rejects, skips duplicate pi entry ids, and stores the synthesized id for header lines without one. Nil-map guards were added to cell indexing and key-value view application.
- Verification after fixes: `gofmt -l .` prints nothing, `go vet ./...` passes, `go test -count=1 ./...` passes (292 tests pass, 0 fail in verbose count), and `go test -race -count=1 ./...` passes. Bounded benchmarks measured in-memory Get at 257.2 ns/op and text Find at 32.80 ms/op. Export count stays at 40, the largest root file is 594 lines (`db_test.go`), and all four examples exit zero. A 17 MiB pi message entry now imports as skipped with exit zero instead of aborting the import.

## PRD 007 cross-platform lock addendum

Recorded 2026-12-11 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, after implementing PRD 007 (cross-platform lock):

- Module dependencies unchanged: `go list -m all` prints the main module plus exactly `github.com/google/uuid v1.6.0` and `lukechampine.com/blake3 v1.0.0`, and `git diff go.mod go.sum` is empty. The Windows lock uses the standard library kernel32 `LockFileEx` entry point through a lazy DLL proc, because stdlib `syscall` on Windows does not expose `LockFileEx` or its flag constants.
- Exported API count unchanged at 40 top-level declarations from `go doc -all .` (platform helpers are unexported), at most 40 (PRD 007 NFR-001). Largest root file remains 594 lines (`db_test.go`), under the 600-line cap (PRD 007 NFR-002).
- Platform split: `platform_unix.go` (linux, darwin, freebsd, openbsd, netbsd, dragonfly build tags) keeps `flock` locking and open-plus-sync directory sync. `platform_windows.go` takes the non-blocking exclusive lock with `LockFileEx` flags `LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY` over a 2^64-1 byte range from offset 0 and treats directory sync as a no-op. Lock release stays handle-close on both families. The kill-recovery integration test now kills its helper with the portable process kill method instead of `syscall.SIGKILL`.
- Verification: `gofmt -l .` prints nothing, linux `go vet ./...` passes, `go test -count=1 ./...` passes on linux, and `go test -race -count=1 ./...` passes on linux. Cross-compilation passes for `GOOS=windows go build ./...`, `GOOS=windows go vet ./...`, `GOOS=darwin go build ./...`, `GOOS=darwin go vet ./...`, `GOOS=freebsd go build ./...`, `GOOS=openbsd go build ./...`, and `GOOS=netbsd go build ./...`.
- Boundary: no Windows or macOS host was available, so non-linux runtime behavior is compile-verified only. Running the suite on those hosts remains future CI work, as recorded in PRD 007 assumptions.
- Examples: all four examples exit zero on linux.

## Cross-compilation codesweep addendum

Recorded 2026-12-11 after three read-only sweep subagents audited production builds, tests/examples/benchmarks, and runtime semantics across platforms with no production-code defects found on claimed targets.

- Build matrix: all 33 toolchain GOOS/GOARCH pairs for the claimed operating systems build, plus windows/arm64 and `go vet` and test-binary link checks for windows and darwin. Unsupported targets (solaris, aix, plan9, js/wasm, illumos, wasip1) fail cleanly with missing platform helpers. Android selects the unix helpers through the linux build constraint and remains unsupported and untested. Dependencies stay pure Go with no cgo files in either allowed module.
- Windows lock audit: the `LockFileEx` lazy-DLL call matches the Win32 signature and Go's own generated wrapper argument-for-argument on amd64, arm64, and 386, fails closed on error, and releases on handle close. The earlier audit wording "full 4 GiB range" was corrected: both length words are `0xffffffff`, a 2^64-1 byte range from offset 0.
- Test portability fixes: the five read-only-directory seal tests now skip on Windows, where a read-only directory attribute does not block file creation. Both durable-open test helpers register a cleanup close so failure paths cannot leak handles over temp-directory removal on Windows. A stale SIGKILL message string was reworded, one raw test handle gained a deferred close, and the reopen benchmark iteration closes its DB through a per-iteration closure.
- Documented platform caveats (README limits and PRD 007 assumptions): Windows directory sync is a no-op, so directory-entry durability after power loss relies on NTFS journal replay in a narrow store-creation window while synced file contents stay durable; only `ErrStoreIO` is stable for lock contention across platforms; and Windows `0600` modes do not enforce owner-only access because NTFS ACLs inherited from the parent directory govern readability.
- Verification after fixes: `gofmt -l .` prints nothing, linux `go vet ./...` passes, `GOOS=windows go vet ./...` passes, and `GOOS=darwin go vet ./...` passes. Non-linux runtime behavior remains compile-verified only, as recorded in PRD 007.

## PRD 008 inspect store addendum

Recorded 2026-12-12 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, after implementing PRD 008 (inspect store metadata):

- Exported API count: 44 top-level declarations from `go doc -all .` (`Metadata`, `ContractMetadata`, `ManifestEdit`, and `InspectStore` added; PRD 008 NFR-001 supersedes the earlier 40 cap and AGENTS.md records the new cap in the same change).
- Read-only inspection: `InspectStore` returns genesis format, seal limits, payload limit, hash mode, contract name/version/hash entries, and manifest edits in order. It takes no writer lock, works while a writer holds the store open, creates no files on a missing directory, leaves store files byte-identical, ignores a torn final manifest line, and matches `ErrKindGenesisMismatch` on a genuine format-3 store.
- Verification: `gofmt -l .` prints nothing, linux `go vet ./...` passes, `GOOS=windows go vet ./...` passes, `go test -count=1 ./...` passes, and `go test -race -count=1 ./...` passes. Largest source file remains under the 600-line cap.

## PRD 009 batch inspect addendum

Recorded 2026-12-12 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, after implementing PRD 009 (batch inspect):

- Exported API count: 46 top-level declarations from `go doc -all .` (package-level `Inspect` and the `DB.Inspect` method added; PRD 009 NFR-001 supersedes the 44 cap from PRD 008).
- Batch semantics: `Inspect` runs `InspectStore` across a bounded pool of 32 workers into index-aligned result slots, then calls the error handler once per failed index in input order. Inspection stays lock-free on every path, including batch inspection while a writer holds one of the listed stores open. The DB method delegates to the directory read for durable stores and answers genesis facts with no edits for in-memory stores.
- Parallel measurement: a throwaway probe over 2000 small durable stores measured a sequential `InspectStore` loop at 601ms against 187ms for the parallel batch, about 3.2x faster with identical success counts. `BenchmarkInspectBatchStores_FR009` over 512 stores measured 48.4ms per batch operation at 3 iterations.
- Mutation checks in a throwaway repo copy, each killed by the existing inspect tests: writing every success into result slot 0 fails the batch alignment test, reporting the first error for every handler call fails the sentinel assertions, removing the handler post-pass fails both handler tests, and making `InspectStore` take the writer lock fails both while-writer-open tests.
- Verification: `gofmt -l .` prints nothing, linux `go vet ./...` passes, `GOOS=windows go vet ./...` passes, `go test -count=1 ./...` passes, and the race detector passes on the inspect tests and the full suite.

## Inspect review fixes addendum

Recorded 2026-12-12 after a read-only code review of the PRD 008 and 009 changes returned request-changes with one high-severity race, since fixed:

- First-seal race: `InspectStore` (and `ValidateGenesisContracts`, which shares the path) could spuriously fail while a writer performed its first seal, falling back to a vanishing or empty active segment. `readGenesisPayload` now retries the active-segment fallback through a shared genesis-state read that also returns manifest edits, so inspection re-reads the manifest and lands on the sealed path once the seal edit appears. Pinned by a concurrent first-seal test spinning inspection during 25 seals. `InspectStore` now uses that single shared read instead of re-reading `CURRENT.json` and the manifest.
- PRD 008 success criterion corrected: an existing empty directory returns `ErrStoreIO`, and only the empty dir string returns `ErrInvalidInput`. Tests now pin exact contract order, exact edit sequence with seal and fork fields, byte-identical files while a writer holds the store open, memory genesis contracts after a replacement fork, corrupt `CURRENT.json` and manifest lines, sealed format-3 inspection, duplicate-directory batches, and deep equality for method-vs-directory inspection and torn-tail edits.
- Documentation: `Metadata` documents the limit fields, `DB.Inspect` documents nil handling, `InspectStore` states manifest seal facts return as recorded without trailer comparison, README no longer claims there is no read-only mode next to lock-free inspection, and the PRD 009 speedup criterion notes the ratio varies with cache state.
- Verification after fixes: `gofmt -l .` prints nothing, linux `go vet ./...` passes, `GOOS=windows go vet ./...` passes, `go test -count=1 ./...` passes, inspect tests pass repeated runs under the race detector, and the full race suite passes.
