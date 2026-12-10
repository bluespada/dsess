# Release audit

Recorded 2026-12-10 on host CheyTac, linux/amd64, go1.27.5-X:nodwarf5, for PRD 001 first release.

- Module dependencies: `go list -m all` prints only `github.com/bluespada/dsess`; `go.mod` has zero `require` directives (NFR-001).
- JSON record audit: `TestIntegrationPersistedLinesParseAsJSON_NFR002` in `test/` opens a durable store, seals it, appends after sealing, closes it, then parses every persisted `.jsonl` line and `CURRENT.json` from disk (NFR-002).
- Exported API count: 23 top-level declarations from `go doc -all .` (types, functions, and methods; struct fields are not separate declarations), at most 30 (NFR-003).
- Source file sizes: largest file is 457 lines (`db_test.go`); no source file exceeds 600 lines (NFR-004).
- Test suite timing: `go test -count=1 ./...` passes in 0.336s wall time on the audit host, within 60 seconds (NFR-005).
- Kill recovery: `TestIntegrationKillAndReopen_FR009` in `test/` writes from a child process, kills it with SIGKILL after the acknowledged Set, and verifies the value after reopen (NFR-009).
- Benchmarks: recorded in `benchmarks/RESULTS.md`; in-memory Get and text Find meet the NFR-007 and NFR-008 targets.
- Formatting and vet: `gofmt -l .` prints nothing and `go vet ./...` passes.
