---
name: Configurable payload size limit
description: Per-cell payload size option resolved at open, recorded in genesis, mismatch-checked on reopen, and enforced on append.
status: complete
tasks:
  - specs/tasks/T03-configurable-payload-size-limit.yml
authored:
  - bluespada
createdAt: 2026-12-10T15:11:11Z
updatedAt: 2026-12-10T15:44:53Z
---

# PRD: Configurable payload size limit

**Spec ID**: `003-configurable-payload-size-limit`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

Each store gains a configurable limit on the size of an individual cell payload. The limit is resolved from open options, recorded in the genesis birth record, checked on reopen, and enforced before any cell is committed.

## 2. Problem Statement

### Current State

No payload size limit exists. A caller may append a payload of any size, and the store accepts, seals, and later loads it whole. Seal byte limits only close a segment after the threshold is crossed; a single payload larger than the threshold is still accepted. A mistaken or runaway write can therefore grow memory and disk usage without any bound being enforced at the point of append.

### Desired State

The caller declares a maximum payload size in open options. Stores created from now on record the resolved limit in their genesis record. Reopening with a different limit fails before any recovery write. Appending a cell whose payload exceeds the effective limit is rejected with the store state unchanged, while reading back historical cells is unaffected.

### Business Impact

Benefits: accidental oversized writes fail fast with a named error instead of silently inflating the store; the limit is part of the store birth policy, so a store cannot be reopened under a quietly different limit. Risks if not delivered: unbounded single-cell growth remains possible through every append path, including key-value writes.

## 3. Functional Requirements

- **FR-001**: The system MUST resolve an unset or zero payload limit option to a default of 16777216 bytes (16 MiB) for durable and in-memory stores.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: The system MUST return an error matching `ErrInvalidInput` when the supplied payload limit option is negative.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: A newly created store MUST record its resolved payload limit in the genesis birth record at sequence 0.
  Priority: High | Status: Verified | Verification: Test
- **FR-004**: Opening an existing store MUST compare the resolved supplied payload limit against the limit recorded in its genesis birth record before any recovery write.
  Priority: High | Status: Verified | Verification: Test
- **FR-005**: A payload limit mismatch at open MUST return an error matchable with `errors.Is` against a coarse sentinel declared in the single failure unit.
  Priority: High | Status: Verified | Verification: Test
- **FR-006**: A payload limit mismatch at open MUST leave every store file unchanged.
  Priority: High | Status: Verified | Verification: Test
- **FR-007**: A genesis birth record from the format era before payload limits were recorded MUST fail open with an error matching `ErrKindGenesisMismatch`.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-008**: Appending a cell whose payload byte length exceeds the effective payload limit MUST be rejected with an error matching `ErrInvalidInput`.
  Priority: High | Status: Verified | Verification: Test
- **FR-009**: A rejected oversized append MUST index no cell.
  Priority: High | Status: Verified | Verification: Test
- **FR-010**: A rejected oversized append MUST leave the current leaf unchanged.
  Priority: High | Status: Verified | Verification: Test
- **FR-011**: A batch append containing any oversized payload MUST be rejected as a whole, indexing no cell from the batch.
  Priority: High | Status: Verified | Verification: Test
- **FR-012**: A key-value write whose resulting cell payload exceeds the effective payload limit MUST be rejected with an error matching `ErrInvalidInput`.
  Priority: High | Status: Verified | Verification: Test
- **FR-013**: The payload limit MUST be measured per cell on the raw payload bytes carried by that cell.
  Priority: High | Status: Verified | Verification: Test
- **FR-014**: The payload limit MUST NOT count cell envelope fields, dependency refs, or consumes refs toward the measured size.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-015**: Opening a store MUST succeed when a historically appended cell payload exceeds the effective payload limit.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-016**: Creating a store MUST succeed when the genesis birth record itself exceeds the effective payload limit.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-017**: Forking MUST NOT change the effective payload limit of a store.
  Priority: Medium | Status: Verified | Verification: Test

## 4. Non-Functional Requirements

- **NFR-001**: The exported API surface MUST NOT exceed 40 top-level exported declarations including error sentinels, counted from generated API documentation at each release.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-002**: No source file MUST exceed 600 lines, verified by line count at each release.
  Priority: Medium | Status: Verified | Verification: Inspection
- **NFR-003**: Release benchmarks over the 10,000-cell fixture MUST keep in-memory Get under 100 microseconds per operation and text Find under 50 milliseconds per query, measured per release benchmark run.
  Priority: Medium | Status: Verified | Verification: Test

## 5. Success Criteria

### Functional Validation

- [x] A fresh store records the resolved payload limit (16 MiB when unset) in its genesis record.
- [x] A negative payload limit fails durable and in-memory open with `ErrInvalidInput`.
- [x] Reopening a recorded store with a different payload limit fails with a sentinel-matchable error and leaves all store files unchanged.
- [x] A format 2 genesis fails open with `ErrKindGenesisMismatch` and leaves store files unchanged.
- [x] A payload of exactly the limit appends; a payload one byte larger is rejected with no cell indexed and the leaf unchanged.
- [x] A batch with one oversized cell indexes no cell.
- [x] An oversized key-value write is rejected and the prior value still reads back.
- [x] A store containing a committed cell larger than the effective limit opens and reads that cell back.
- [x] Store creation succeeds with a 1-byte payload limit even though the genesis record is larger than 1 byte.

### Security Validation

- [x] No new error path returns an unmatchable failure: every new failure matches a coarse sentinel with `errors.Is`.

### Performance Validation

- [x] Release benchmarks meet the Get and Find targets in NFR-003.

### Operational Validation

- [x] `gofmt -l .` reports nothing, `go vet ./...` passes, and `go test ./...` passes.
- [x] Exported declaration count stays at or under 40 and no source file exceeds 600 lines.

## 6. Assumptions

- The host process is trusted, as in PRD 002; the payload limit is an accident guardrail for caller mistakes and runaway writes, not a defense against hostile in-process code.
- No released store depends on the previous genesis format, so breaking it is acceptable: current-format genesis records always carry a positive payload limit, and older formats fail open under FR-007.
- Historical cells remain readable in full at open; bounding load-time memory for oversized historical cells is accepted residual behavior under FR-015.

## 7. Out of Scope

- Rejecting or truncating historical cells at open when they exceed the effective limit.
- Per-kind payload limits, per-batch total limits, and serialized-line measurement.
- Changing the payload limit of a recorded store over its lifetime, including through fork.
- Opening or migrating stores written in the pre-limit genesis format.
- Chunked, compressed, or streamed payload storage.

## 8. Dependencies

- PRD 002 genesis birth record and unified error sentinels (`specs/prd/002-genesis-contracts-levels.md`).
- The existing seal-limit option resolution pattern (zero resolves to a default, negative rejected) in PRD 001.
- Numbering and frontmatter conventions in `specs/SPECS.md`.

## 9. Open Questions

None. All sizing, measurement, enforcement-scope, and genesis-recording decisions were settled with the requester on 2026-12-10: 16 MiB default, raw per-cell payload bytes, appends-only enforcement, and record-plus-mismatch-check in genesis. Pre-limit format stores are rejected rather than adopted, as no released store depends on them (decided 2026-12-10).
