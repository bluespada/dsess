---
name: Optional hash sequence
description: Optional BLAKE3 hash-chain sequence or numeric sequence per store, with seq carried as a string in both modes and the mode recorded in genesis.
status: complete
tasks:
  - specs/tasks/T04-optional-hash-sequence.yml
authored:
  - bluespada
createdAt: 2026-12-11T11:44:20Z
updatedAt: 2026-12-11T12:30:56Z
---

# PRD: Optional hash sequence

**Spec ID**: `004-optional-hash-sequence`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

Each store selects one of two sequence modes at open. In the default BLAKE3 mode, a cell's sequence value is its chained BLAKE3 digest: every cell links to the previous cell through a prev-hash field anchored at the zero hash for genesis, and sealed segments commit a Merkle root over the cell hashes. In numeric mode, selected by disabling the hash, the sequence value is the decimal position `0, 1, 2, …` up to the maximum `int64`, genesis is position 0, and no hashes are computed or verified. The mode is recorded in the genesis birth record, checked on reopen, and the sequence is carried as a string in JSON lines and in the public cell shape in both modes.

## 2. Problem Statement

### Current State

Every store always hashes. Cell sequence is a stored integer assigned `0, 1, 2, …`, the content hash is computed over that integer among other fields, and segments always commit Merkle roots. A caller who does not want hashing cost or integrity machinery has no way to opt out: the integer counter is both the stored sequence and a hard ceiling baked into the format, and cell hashes recompute the sequence input on every load. There is also no mode in which the sequence identity itself is the hash, anchored at a zero genesis value and chained cell to cell.

### Desired State

The caller selects the sequence mode in open options. Stores created from now on record the mode in their genesis record at a new format era. Reopening with the other mode fails before any recovery write. BLAKE3-mode stores prove order and completeness through the hash chain and segment Merkle roots; numeric-mode stores prove order through decimal contiguity and compute no hashes. Sequence values are strings in both modes: decimal positions in numeric mode, hex chained digests in BLAKE3 mode.

### Business Impact

Benefits: callers who need tamper-evident ordering get a hash chain with a zero-hash genesis anchor and no numeric ceiling anywhere in the stored format; callers who want the simplest append-only log get plain decimal sequencing with zero hashing cost on append, seal, and load. Risks if not delivered: hashing remains mandatory overhead for every store, and the stored integer sequence remains a format-level ceiling that hash-mode stores should not have.

## 3. Functional Requirements

- **FR-001**: The system MUST resolve an unset hash-disable option to BLAKE3 mode for durable and in-memory stores, and MUST select numeric mode when the option is set, for both open operations.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: In every mode, a cell's sequence value MUST be carried as a string: decimal position text in numeric mode and the hex chained digest in BLAKE3 mode. Genesis MUST be sequence position 0 in numeric mode.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: In BLAKE3 mode, every cell MUST carry a prev-hash link equal to the previous appended cell's sequence value, with the genesis cell's link equal to the 64-character zero hash, and the cell's sequence value MUST equal its content hash computed over the link and the remaining cell fields.
  Priority: High | Status: Verified | Verification: Test
- **FR-004**: In numeric mode, every cell MUST carry an empty prev-hash link and an empty content hash, and genesis MUST record sequence `"0"`.
  Priority: High | Status: Verified | Verification: Test
- **FR-005**: A newly created store MUST record its resolved sequence mode in the genesis birth record at a new format era, and a genesis record from an earlier format era MUST fail open with an error matching `ErrKindGenesisMismatch`.
  Priority: High | Status: Verified | Verification: Test
- **FR-006**: Opening an existing store MUST compare the supplied mode against the genesis-recorded mode before any recovery write; a mismatch MUST return an error matching `ErrKindGenesisMismatch` and leave every store file unchanged.
  Priority: High | Status: Verified | Verification: Test
- **FR-007**: Loading a BLAKE3-mode store MUST verify the chain sequentially: each cell's prev-hash link MUST equal the previous cell's sequence, each cell's sequence MUST equal its recomputed content hash, and a break MUST fail open matching `ErrCorruptStore`.
  Priority: High | Status: Verified | Verification: Test
- **FR-008**: Loading a numeric-mode store MUST verify decimal contiguity from position 0, MUST reject a cell with a non-decimal sequence or a non-empty hash field, and MUST perform no hash verification.
  Priority: High | Status: Verified | Verification: Test
- **FR-009**: Every append path (single, batch, key-value, consume, rewind, fork) MUST assign sequence values and links for the store mode, with batch cells chained in input order in BLAKE3 mode.
  Priority: High | Status: Verified | Verification: Test
- **FR-010**: In numeric mode, an append whose last assigned position would exceed the maximum `int64`, or that starts from an exhausted sequence, MUST be rejected matching `ErrInvalidInput` with no cell indexed and the leaf unchanged. BLAKE3 mode MUST NOT reject on a numeric ceiling ground.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-011**: Sealing in BLAKE3 mode MUST commit a Merkle root over the decoded cell hashes with the trailer chained to the previous segment root (zero hash for the first segment); sealing in numeric mode MUST write empty root and chain fields. Loading MUST verify roots and chains in BLAKE3 mode and skip them in numeric mode.
  Priority: High | Status: Verified | Verification: Test
- **FR-012**: Fork records MUST carry the target cell's sequence string in both modes, and contract effectiveness at a cell MUST resolve through internal position in both modes.
  Priority: High | Status: Verified | Verification: Test
- **FR-013**: Read ordering (Get path resolution, Find tie-breaking, All order) MUST follow internal position sequence in both modes, unchanged by the stored sequence representation.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-014**: The read-only genesis validation operation MUST accept stores of either mode, verifying the genesis cell under the recorded mode.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-015**: The exported cell-hash operation MUST compute its digest over the prev-hash link and the remaining cell fields, excluding the sequence and content-hash fields themselves, and MUST return an empty string for a nil cell.
  Priority: Medium | Status: Verified | Verification: Test

## 4. Non-Functional Requirements

- **NFR-001**: The exported API surface MUST NOT exceed 40 top-level exported declarations including error sentinels, counted from generated API documentation at each release. The sequence-mode option and the prev-hash cell field are struct fields and MUST NOT add declarations.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-002**: No source file MUST exceed 600 lines, verified by line count at each release.
  Priority: Medium | Status: Verified | Verification: Inspection
- **NFR-003**: Release benchmarks over the 10,000-cell fixture MUST keep in-memory Get under 100 microseconds per operation and text Find under 50 milliseconds per query, measured per release benchmark run.
  Priority: Medium | Status: Verified | Verification: Test

## 5. Success Criteria

### Functional Validation

- [x] A fresh store in each mode records the mode and format era in genesis; numeric genesis is seq `"0"` with empty hash fields, BLAKE3 genesis links to the zero hash.
- [x] Appends, batches, key-value writes, consume, rewind, and fork assign correct seq strings and links in both modes.
- [x] Reopening with the other mode fails `ErrKindGenesisMismatch` with store files unchanged; reopening with the recorded mode succeeds in both modes.
- [x] A tampered BLAKE3-mode cell fails open matching `ErrCorruptStore`; a tampered numeric-mode payload value loads with no hash error.
- [x] Sealed trailers carry Merkle roots and the zero-hash first chain link in BLAKE3 mode, and empty hash fields in numeric mode; both reopen and read back.
- [x] A numeric-mode append at the `int64` ceiling succeeds once and the next append fails `ErrInvalidInput` with no cell indexed.
- [x] An earlier-format genesis fails open matching `ErrKindGenesisMismatch`.
- [x] Find and All ordering matches append position in both modes.

### Security Validation

- [x] No new error path returns an unmatchable failure: mode mismatch reuses `ErrKindGenesisMismatch`, exhaustion reuses `ErrInvalidInput`, and chain breaks reuse `ErrCorruptStore`.

### Performance Validation

- [x] Release benchmarks meet the Get and Find targets in NFR-003.

### Operational Validation

- [x] `gofmt -l .` reports nothing, `go vet ./...` passes, and `go test ./...` passes.
- [x] Exported declaration count stays at or under 40 and no source file exceeds 600 lines.

## 6. Assumptions

- The host process is trusted, as in PRD 002 and PRD 003. Numeric mode deliberately drops tamper detection: structural checks, contract payload validation, and sequence contiguity still run on load, but modified payload bytes are not detected by hash.
- No released store depends on the previous genesis format, so breaking it is acceptable: format-era stores before this change fail open under FR-005 instead of being dual-verified, matching the PRD 003 precedent.
- The in-memory next-position counter remains an internal implementation detail in both modes; in BLAKE3 mode it is never persisted as sequence authority and no append is rejected over its ceiling.
- Contract hashes are unchanged in both modes; disabling cell and segment hashing does not disable contract drift detection.

## 7. Out of Scope

- Migrating or dual-verifying stores written in earlier genesis formats.
- Disabling contract hashes.
- Per-cell or per-append mode switching inside one store.
- A helper converting a sequence string to an integer in the public API; numeric-mode callers who need the integer parse the decimal string themselves.
- Changing the payload limit, seal limits, or contract rules.

## 8. Dependencies

- PRD 002 genesis birth record, BLAKE3 contexts, and unified error sentinels (`specs/prd/002-genesis-contracts-levels.md`).
- PRD 003 genesis recording plus mismatch-at-open pattern (`specs/prd/003-configurable-payload-size-limit.md`).
- Numbering and frontmatter conventions in `specs/SPECS.md`.

## 9. Open Questions

None. All decisions were settled with the requester on 2026-12-11: optional mode via a hash-disable option defaulting to BLAKE3, sequence carried as a string in both modes (decimal in numeric mode, chained hex digest in BLAKE3 mode), zero-hash genesis anchor as the genesis prev-hash link, segment Merkle roots over cell hashes in BLAKE3 mode and empty in numeric mode, mode recorded in genesis with mismatch rejected on reopen, and earlier-format stores rejected for recreation.
