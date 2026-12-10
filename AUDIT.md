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
