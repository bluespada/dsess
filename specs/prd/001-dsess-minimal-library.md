---
name: Dsess minimal library
description: A small embeddable cell-tree store with Set, Get, and Find, durable in JSON text form.
status: complete
tasks:
  - specs/tasks/T01-dsess-minimal-library.yml
authored:
  - bluespada
createdAt: 2026-12-10T07:10:12Z
updatedAt: 2026-12-10T09:37:12Z
---

# PRD: Dsess minimal library

**Spec ID**: `001-dsess-minimal-library`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

Dsess is a small embeddable store that keeps an append-only tree of immutable cells, exposing Set, Get, and Find over JSON values. It targets host applications that need durable, branchable history without operating a separate service.

## 2. Problem Statement

### Current State

No store library exists in this repository yet. Host applications that need durable sessions or a small database must adopt a general-purpose database, hand-roll an append-only log, or keep history only in memory.

### Desired State

A host application can embed the library, open a durable or in-memory store, write JSON values, read them back on the current branch, query them by text or prefix, rewind or branch without losing history, and reopen a durable store with exactly the acknowledged records present.

### Business Impact

Benefits: embeddable with no service to operate; history is inspectable as plain text; downstream applications can build their own databases on the same core. Risks if not delivered: each host application reimplements durable append, branching, and search inconsistently, or adopts a heavyweight database for a small-record workload.

## 3. Functional Requirements

- **FR-001**: The system MUST open a durable store at a caller-supplied directory, creating the directory when it does not exist.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: The system MUST open an in-memory store that persists nothing to disk.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: The system MUST seal a segment automatically when the cell-count limit is reached, with a default limit of 2049 payload cells, the seal trailer not counted.
  Priority: High | Status: Verified | Verification: Test
- **FR-004**: The system MUST seal a segment automatically when the byte limit is reached, with a default limit of 16 MiB.
  Priority: High | Status: Verified | Verification: Test
- **FR-005**: A caller MUST be able to override either seal limit per store.
  Priority: High | Status: Verified | Verification: Test
- **FR-006**: A caller MUST be able to seal the current segment on demand.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-007**: The system MUST record a genesis cell at sequence 0 carrying the store's birth policy.
  Priority: High | Status: Verified | Verification: Test
- **FR-008**: A caller MUST be able to append a cell with a kind name and a JSON payload, receiving the new cell's ref.
  Priority: High | Status: Verified | Verification: Test
- **FR-009**: An appended cell MUST become a child of the current leaf, and the leaf MUST advance to the new cell.
  Priority: High | Status: Verified | Verification: Test
- **FR-010**: A cell MUST NOT change after its append is acknowledged.
  Priority: High | Status: Verified | Verification: Test
- **FR-011**: A caller MUST be able to register a custom kind with a verifier function.
  Priority: High | Status: Verified | Verification: Test
- **FR-012**: An append rejected by a kind verifier MUST leave no visible cell.
  Priority: High | Status: Verified | Verification: Test
- **FR-013**: A cell's dependency refs MUST resolve to existing cells at append time.
  Priority: High | Status: Verified | Verification: Test
- **FR-014**: A consumed ref MUST be settleable exactly once; a second consume MUST be rejected.
  Priority: High | Status: Verified | Verification: Test
- **FR-015**: A batch append MUST be all-or-nothing visible to readers.
  Priority: High | Status: Verified | Verification: Test
- **FR-016**: A durable append MUST NOT be acknowledged before its records are durable.
  Priority: High | Status: Verified | Verification: Test
- **FR-017**: A caller MUST be able to set a key to a JSON value.
  Priority: High | Status: Verified | Verification: Test
- **FR-018**: A caller MUST be able to read the newest value set for a key on the current leaf path.
  Priority: High | Status: Verified | Verification: Test
- **FR-019**: A caller MUST be able to delete a key so reads on the current leaf path report it absent.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-020**: A caller MUST be able to move the leaf to an existing cell, with all history retained.
  Priority: High | Status: Verified | Verification: Test
- **FR-021**: Appending after a leaf move MUST create a sibling branch without altering the earlier branch.
  Priority: High | Status: Verified | Verification: Test
- **FR-022**: A caller MUST be able to find cells by text on the current leaf path by default, ranked by relevance.
  Priority: High | Status: Verified | Verification: Test
- **FR-023**: A caller MUST be able to find cells by key prefix.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-024**: A caller MUST be able to find cells filtered by kind.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-025**: A caller MUST be able to iterate cells in sequence order within a prefix.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-026**: Reopening a durable store MUST return every acknowledged cell.
  Priority: High | Status: Verified | Verification: Test
- **FR-027**: Recovery MUST discard an incomplete tail beyond the last committed record, leaving the acknowledged prefix intact.
  Priority: High | Status: Verified | Verification: Test
- **FR-028**: Verification MUST detect a modified cell line inside a sealed segment.
  Priority: High | Status: Verified | Verification: Test
- **FR-029**: A second writable open of the same durable directory MUST be refused while the first remains open.
  Priority: High | Status: Verified | Verification: Test
- **FR-030**: Closing a store MUST release the directory so a later open succeeds.
  Priority: High | Status: Verified | Verification: Test
- **FR-031**: A loaded cell whose parent is missing MUST stay out of the live tree and MUST NOT advance the leaf.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-032**: The repository MUST contain a test directory holding automated tests that cover the functional requirements.
  Priority: High | Status: Verified | Verification: Inspection
- **FR-033**: The repository MUST contain examples showcasing Set, Get, and Find in a small runnable program.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-034**: The repository MUST contain benchmarks measuring append, Get, and Find against a 10,000-cell fixture.
  Priority: Medium | Status: Verified | Verification: Test

## 4. Non-Functional Requirements

- **NFR-001**: The library MUST declare zero external module dependencies, verified by inspecting the module manifest at each release.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-002**: Every persisted cell record MUST parse as one JSON value per line, verified over the test fixtures at each release.
  Priority: High | Status: Verified | Verification: Test
- **NFR-003**: The exported API surface MUST NOT exceed 30 top-level exported declarations (types, functions, and methods; struct fields excluded) at first release, counted from the generated API documentation.
  Priority: Medium | Status: Verified | Verification: Inspection
- **NFR-004**: No source file MUST exceed 600 lines at first release, verified by line count over the repository.
  Priority: Medium | Status: Verified | Verification: Inspection
- **NFR-005**: The full test suite MUST complete within 60 seconds on the development machine, measured per test run at each release.
  Priority: Medium | Status: Verified | Verification: Test
- **NFR-006**: The benchmark suite MUST complete within 5 minutes with recorded results for append, Get, and Find, measured per release benchmark run.
  Priority: Medium | Status: Verified | Verification: Test
- **NFR-007**: In the recorded release benchmarks, in-memory Get MUST average under 100 microseconds per operation over the 10,000-cell fixture.
  Priority: Medium | Status: Verified | Verification: Test
- **NFR-008**: In the recorded release benchmarks, in-memory text Find MUST average under 50 milliseconds per query over the 10,000-cell fixture.
  Priority: Medium | Status: Verified | Verification: Test
- **NFR-009**: A durable append acknowledged before an abrupt process kill MUST be present after reopen, verified by the crash-recovery test at each release.
  Priority: High | Status: Verified | Verification: Test

## 5. Success Criteria

### Functional Validation

- [x] Set then Get returns the written JSON value on the same branch (FR-017, FR-018).
- [x] Rewinding then appending creates a sibling branch; reads on each branch return that branch's value (FR-020, FR-021).
- [x] Text Find returns matching cells ranked by relevance; prefix Find returns only matching keys (FR-022, FR-023).
- [x] Reopening a durable store returns every acknowledged cell (FR-026).
- [x] A custom kind's verifier rejects an invalid append with no visible cell (FR-011, FR-012).
- [x] Sealing at a 3-cell limit produces the expected sealed segments (FR-003).
- [x] The example program runs end-to-end (FR-033).

### Security Validation

- [x] Verification detects a flipped byte in a sealed cell line (FR-028).
- [x] A second writable open is refused while the first is open (FR-029).
- [x] Recovery after a torn tail keeps the acknowledged prefix intact (FR-027, NFR-009).

### Performance Validation

- [x] Benchmark results for append, Get, and Find are recorded in the benchmarks directory (FR-034, NFR-006).
- [x] Recorded in-memory Get and Find means meet the NFR-007 and NFR-008 targets.

### Operational Validation

- [x] The full test suite passes within 60 seconds (NFR-005).
- [x] The module declares zero external dependencies (NFR-001).

## 6. Assumptions

- Exactly one writer opens a durable store at a time; other processes are out of scope for the minimal version.
- The minimal version targets Linux only.
- The host process is trusted; the library defends against corruption, torn writes, and stale writers, not hostile in-process code.
- Stores hold cells in memory at minimal-version scale; lazy loading is a later optimization with the same API.
- Segments are immutable once sealed; history is never rewritten in place.

## 7. Out of Scope

- Any daemon, service, socket, or network interface.
- Pluggable storage drivers; the minimal version ships one durable encoding and one in-memory mode.
- Binary storage encodings of any kind.
- Distributed replication, consensus, and signed external proofs.
- Segment merging, retention, and prefix-drop garbage collection.
- Importing or migrating existing session files from other systems.
- Read-only viewer modes and cross-process readers.
- Per-store storage quotas.

## 8. Dependencies

- None at runtime. The library depends only on the standard tooling already used by the host project.

## 9. Open Questions

None. Resolved by default on 2026-12-10: the 2049 seal limit counts payload cells only; Find defaults to the current leaf path; the minimal version targets Linux only.
