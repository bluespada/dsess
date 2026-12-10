---
name: Genesis contracts levels and unified errors
description: Contract metadata in genesis, BLAKE3 hashing, UUIDv7 level files, fork levels, public consume, and unified error sentinels.
status: complete
tasks:
  - specs/tasks/T02-genesis-contracts-levels.yml
authored:
  - bluespada
createdAt: 2026-12-10T10:27:53Z
updatedAt: 2026-12-10T11:17:14Z
---

# PRD: Genesis contracts levels and unified errors

**Spec ID**: `002-genesis-contracts-levels`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

Dsess stores gain a declared data contract recorded at store birth, a versioned hash format, forked storage levels identified by time-ordered ids, exactly-once consumption as a first-class operation, and one unified error vocabulary. The result is that a changed struct or contract is detected at open instead of silently corrupting reads later.

## 2. Problem Statement

### Current State

Kind registration is an in-memory verifier function with no declared payload shape, no version, and no durable record. Reopening a store loses every registration, and a payload can be appended under a kind without ever being checked against the struct the caller believes it holds. Internal record kinds are reachable through the generic append path. Hashing is SHA-256 with an unversioned field concatenation. Segment files are named by sequence number. Every failure is a fresh formatted error, so callers match on message text.

### Desired State

A caller declares every kind contract before opening the store. The contract set is recorded in the genesis record at sequence 0 and checked on every open. Payloads are validated against the contract before they are stored. Hashes use BLAKE3 with domain-separated, length-prefixed encoding. Each level file is named by a UUIDv7 level id. Forking starts a new level at a chosen leaf while rewinding stays inside the current level. A record can be settled exactly once through a public consume operation. Every failure can be matched with `errors.Is` against a sentinel declared in one place.

### Business Impact

Benefits: struct and contract drift fails fast at open with a named error; stored records stay consistent with the contract that admitted them; agent-session workflows gain exactly-once settlement and a compaction path based on settled records. Risks if not delivered: silent payload corruption after struct changes, forked session histories with no storage-level separation, and callers string-matching errors that change during refactors.

## 3. Functional Requirements

- **FR-001**: A newly created store MUST record the complete declared contract set in its genesis record at sequence 0, each contract carrying kind name, version, field metadata, and contract hash in canonical order.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: The caller MUST declare all kind contracts in the open options before the store opens, and the contract set of an open store MUST NOT change through a separate registration call.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: Opening an existing store MUST compare the canonical supplied contracts against the contracts effective for the current level (genesis or latest fork header) before any recovery write, and a mismatch MUST return an error matching `ErrKindGenesisMismatch` with the store unchanged.
  Priority: High | Status: Verified | Verification: Test
- **FR-004**: A read-only validation operation MUST report the same mismatch classification before open, without taking the writer lock and without modifying the store.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-005**: Contract field metadata MUST be derived from registered struct prototypes covering exported JSON fields, flattened embedded structs, skipped `json:"-"` fields, duplicate JSON names rejected, and nil or non-struct prototypes rejected.
  Priority: High | Status: Verified | Verification: Test
- **FR-006**: Appending a contracted payload MUST be rejected, with no cell indexed and the leaf unchanged, when a required field is absent, a non-nullable field is null, an unknown top-level field is present, or a field value is type-incompatible.
  Priority: High | Status: Verified | Verification: Test
- **FR-007**: Cell content hashes and segment digests MUST use BLAKE3 derive-key contexts with length-prefixed field encoding, pinned by golden-vector tests.
  Priority: High | Status: Verified | Verification: Test
- **FR-008**: The stored format MUST identify its hash and genesis era, and opening a pre-contract SHA-256 store MUST fail with a format-era error directing recreation in a new store instead of dual-verifying or silently accepting it.
  Priority: High | Status: Verified | Verification: Test
- **FR-009**: Each segment JSONL file MUST be named by its own UUIDv7 level id, and manifest order MUST remain authoritative for sequence order instead of filename order.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-010**: Forking at a leaf MUST seal the current segment, record a fork header in a new level file carrying the level id, fork source ref and sequence, and the validated replacement contract set (or the contracts effective at that leaf when no replacement is supplied), and MUST set the leaf to the fork source.
  Priority: High | Status: Verified | Verification: Test
- **FR-011**: Forking at the current leaf MUST be available without supplying a ref, with the same contract selection as FR-010.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-012**: Rewinding MUST append its position record inside the current level file and MUST NOT seal a segment or create a new level file.
  Priority: High | Status: Verified | Verification: Test
- **FR-013**: A public consume operation MUST mark a referenced cell dead by settling it exactly once, MUST reject empty, missing, and already-consumed refs, and MUST NOT physically delete the cell from history.
  Priority: High | Status: Verified | Verification: Test
- **FR-014**: Generic append MUST reject reserved internal kinds; key-value writes, rewinding, and consuming MUST use an internal append path.
  Priority: High | Status: Verified | Verification: Test
- **FR-015**: Every library failure MUST be matchable with `errors.Is` against a coarse sentinel declared in one failure unit, passthrough returns MUST preserve the origin identity, and caller verifier errors MUST remain matchable.
  Priority: High | Status: Verified | Verification: Test
- **FR-016**: Get and Find MUST accept an option controlling whether consumed (dead) records are included, and consumed records MUST be excluded by default.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-017**: Loading MUST discard only unterminated or uncommitted tails, and MUST fail open for sealed-segment or committed-record corruption under a distinguishable corrupt-store class.
  Priority: High | Status: Verified | Verification: Test

## 4. Non-Functional Requirements

- **NFR-001**: External dependencies MUST be limited to `lukechampine.com/blake3` and `github.com/google/uuid`, pinned in the module manifest.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-002**: The exported API surface MUST NOT exceed 40 top-level exported declarations including error sentinels, counted from generated API documentation at each release.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-003**: A DB MUST remain single-goroutine by contract: the caller serializes calls or confines a DB to one goroutine including close.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-004**: No source file MUST exceed 600 lines, verified by line count at each release.
  Priority: Medium | Status: Verified | Verification: Inspection
- **NFR-005**: Recorded release benchmarks over the 10,000-cell fixture MUST keep in-memory Get under 100 microseconds per operation and text Find under 50 milliseconds per query, measured per release benchmark run.
  Priority: Medium | Status: Verified | Verification: Test

## 5. Success Criteria

### Functional Validation

- [ ] A fresh store’s genesis record lists every declared contract with version, fields, and hash.
- [ ] Reopening with a changed struct field, changed version, missing kind, or extra kind fails `errors.Is` against `ErrKindGenesisMismatch` and leaves store files unchanged.
- [ ] A contract-violating payload is rejected with no cell indexed and the leaf unchanged.
- [ ] Fork creates a new UUID-named level file with a fork header carrying the validated replacement or snapshot contracts; rewind creates no new file.
- [ ] Consume marks a ref dead once; the second consume and generic appends of reserved kinds fail.
- [ ] Get and Find exclude consumed records by default and include them when the option is set.
- [ ] A pre-contract SHA-256 store fails open with a format-era error.
- [ ] Golden vectors pin BLAKE3 cell and segment digests.

### Security Validation

- [ ] A flipped byte in a sealed segment or a mismatched contract hash fails open.
- [ ] SHA-256-era stores are distinguished by format era instead of producing hash-mismatch confusion.

### Performance Validation

- [ ] Release benchmarks meet the Get and Find targets in NFR-005.

### Operational Validation

- [ ] `gofmt -l .` reports nothing, `go vet ./...` passes, and `go test ./...` passes.

## 6. Assumptions

- The host process is trusted; the library defends against corruption, torn writes, stale writers, and accidental contract drift, not hostile in-process code.
- Exactly one writer opens a durable store at a time; the library remains single-goroutine by contract with caller serialization.
- An immutable sealed segment or acknowledged cell is never rewritten in place; contract changes take effect only in a new level or a new store.
- The minimal version targets Linux only.

## 7. Out of Scope

- Named branch registries beyond a single current leaf.
- Automatic migration that rewrites history in place.
- Compaction execution and summarization, which the caller runs; the library provides consume-as-delete marking, consumed-aware reads, and fork levels as the building blocks.
- Read-only viewer modes and cross-process readers.
- A public transaction or staging API with a separate commit call; batch append remains the commit unit.

## 8. Dependencies

- `specs/SPECS.md` dependency policy allowing exactly the two external modules in NFR-001.
- PRD 001 remains the baseline for cell, segment, and durability semantics not restated here.

## 9. Open Questions

None. All clarification decisions were resolved on 2026-12-10: pre-contract stores are cleanly rejected for recreation; each UUIDv7 names one segment file; fork may carry a replacement contract set; compaction is caller-run with consume-as-delete marking and consumed-aware Get/Find options.
