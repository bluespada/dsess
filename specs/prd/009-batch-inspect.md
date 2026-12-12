---
name: Batch inspect
description: Index-aligned batch inspection of many store directories with a per-index error handler, plus an Inspect method on an open DB.
status: complete
tasks:
  - specs/tasks/T09-batch-inspect.yml
authored:
  - bluespada
createdAt: 2026-12-12T14:35:51Z
updatedAt: 2026-12-12T15:00:41Z
---

# PRD: Batch inspect

**Spec ID**: `009-batch-inspect`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

Two additions build on `InspectStore`. A package-level `Inspect` operation inspects an array of store directories in input order and returns an index-aligned `[]Metadata` slice, calling a caller-supplied error handler once per failed index. An `Inspect` method on an open `DB` returns the same `Metadata` shape for that handle, reading the store directory for durable stores and answering from memory for in-memory stores.

## 2. Problem Statement

### Current State

`InspectStore` covers one durable store directory per call. A session picker holding a list of candidate store folders must loop itself, align results with inputs by hand, and handle each failure inline. An open DB handle exposes no metadata at all, even though the caller already holds the store open. The exported surface is at the 44-declaration cap set by PRD 008.

### Desired State

`Inspect(dirs, onError)` inspects the slice in parallel across a bounded worker pool, returning one `Metadata` per input directory at the same index and reporting failures through the handler without stopping the batch. `DB.Inspect` returns the open store's metadata through the same shape, lock-free for durable stores and from memory for in-memory stores.

### Business Impact

Benefits: session listing code shrinks to one call with per-store error surfacing, and code holding a DB can read its mode, limits, contracts, and edits without reopening by path. Risks if not delivered: every harness reimplements the loop and the alignment bookkeeping.

## 3. Functional Requirements

- **FR-001**: `Inspect` MUST return a slice with the same length as the input slice, holding the `Metadata` for each successful inspection at the matching index and the zero `Metadata` at each failed index.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: When the error handler is non-nil, `Inspect` MUST call it exactly once per failed index, in input order, with that index and the error `InspectStore` returned for it. A nil handler MUST NOT panic and MUST NOT stop the batch.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: `Inspect` with an empty input slice MUST return an empty result and MUST NOT call the handler.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-004**: `DB.Inspect` on a durable DB MUST return the same `Metadata` as `InspectStore` for its directory. On an in-memory DB it MUST return the genesis facts and genesis contracts with no edits. On a closed or nil DB it MUST return an error matching `ErrDBClosed`.
  Priority: High | Status: Verified | Verification: Test
- **FR-005**: Batch and method inspection MUST retain the single-store guarantees: no writer lock taken, no files created or modified, earlier-format stores matching `ErrKindGenesisMismatch`.
  Priority: High | Status: Verified | Verification: Test

## 4. Non-Functional Requirements

- **NFR-001**: The exported API surface MUST NOT exceed 46 top-level exported declarations, superseding the 44 cap in PRD 008 for this operation and method.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-002**: No source file MUST exceed 600 lines, verified by line count at each release.
  Priority: Medium | Status: Verified | Verification: Inspection

## 5. Success Criteria

### Functional Validation

- [x] `Inspect` over mixed valid, missing, and empty directories returns aligned results with zero values at failed indexes and ordered handler calls with index and sentinel-matchable errors.
- [x] Parallel batch inspection of 2000 stores completes measurably faster than a sequential `InspectStore` loop with identical success counts (601ms sequential vs 187ms batch on the audit host; the ratio varies with cache state).
- [x] `Inspect` with a nil handler and with an empty slice behaves as specified.
- [x] `DB.Inspect` matches `InspectStore` on the same durable store, answers genesis facts on an in-memory store, and matches `ErrDBClosed` on closed and nil handles.

### Operational Validation

- [x] `gofmt -l .` reports nothing, `go vet ./...` passes, and `go test ./...` passes.
- [x] Exported declaration count stays at or under 46 and no source file exceeds 600 lines.

## 6. Assumptions

- Batch inspection runs across a bounded worker pool (32 workers) writing indexed result slots, so a 100k-entry slice neither spawns 100k goroutines nor opens unbounded files at once. Handler calls run after the batch finishes, in input order, so deterministic ordering survives parallel reads. Inspection stays lock-free: workers only read files through the same single-store path.
- A failed inspection never aborts the batch. The zero `Metadata` at that index plus the handler call carry the failure.
- Durable `DB.Inspect` delegates to the directory read, so its result is identical to `InspectStore` on the same directory at the same moment, including while this handle holds the writer lock.
- The 46 cap supersedes the 44 cap from PRD 008. Earlier PRDs stand as historical records of their releases.

## 7. Out of Scope

- Parallel inspection and handler concurrency guarantees.
- Recovering from a panicking handler. A handler panic propagates like any callback panic.
- Listing or discovering session store directories under a parent folder.
- Caching inspection results across calls.

## 8. Dependencies

- PRD 008 `InspectStore` (`specs/prd/008-inspect-store.md`).
- PRD 004 hash and numeric modes (`specs/prd/004-optional-hash-sequence.md`).
- PRD 007 platform file handling (`specs/prd/007-cross-platform-lock.md`).
- Numbering and frontmatter conventions in `specs/SPECS.md`.

## 9. Open Questions

None. Decisions settled with the requester on 2026-12-12: batch inspection returns an index-aligned slice with a per-index error handler callback, and an open DB answers the same metadata shape through its own `Inspect` method.
