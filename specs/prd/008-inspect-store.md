---
name: Inspect store metadata
description: Read-only InspectStore returning genesis metadata and manifest edits for a store directory without taking the writer lock or creating files.
status: complete
tasks:
  - specs/tasks/T08-inspect-store.yml
authored:
  - bluespada
createdAt: 2026-12-12T14:33:11Z
updatedAt: 2026-12-12T15:00:41Z
---

# PRD: Inspect store metadata

**Spec ID**: `008-inspect-store`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

A package-level `InspectStore(dir)` operation returns a store's metadata without opening it for writing. It reads the genesis birth record and the manifest edits through the same read paths genesis validation already uses, takes no writer lock, and creates no files. A harness can list and describe session stores, including fork relations from manifest edits, while a writer has one of them open.

## 2. Problem Statement

### Current State

The only read-only operation is `ValidateGenesisContracts`, which compares contracts and returns only an error. Everything else about a store, its format era, limits, hash mode, contract set, sealed segments, and forks, is reachable through the public API only by opening the store, which takes the writer lock and refuses while another writer holds it. Genesis facts otherwise require decoding the genesis cell payload from `All` with a caller-defined mirror struct, and manifest fork relations require parsing store files by hand.

### Desired State

`InspectStore` returns the genesis facts and the manifest edit list for a durable store directory in typed exported shapes. It works while a writer holds the store open, on a closed store, and in a session picker that never opens the sessions it lists. It changes nothing on disk.

### Business Impact

Benefits: session pickers, audits, and harness tooling can describe stores without disturbing writers or decoding unexported payload shapes by hand. Risks if not delivered: every consumer reimplements store-folder parsing, and the only public path to metadata blocks on the writer lock.

## 3. Functional Requirements

- **FR-001**: `InspectStore` MUST return the genesis format era, seal limits, payload limit, and hash mode recorded for the store at `dir`, for both hash-mode and numeric-mode stores.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: `InspectStore` MUST return the genesis contract set as name, version, and hash entries, and MUST return the manifest edits in manifest order with their type, segment, level, fork source, sequence range, cell count, byte count, and Merkle root fields.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: `InspectStore` MUST NOT take the writer lock, MUST succeed while a writer holds the store open, and MUST NOT create or modify any file in the store directory.
  Priority: High | Status: Verified | Verification: Test
- **FR-004**: `InspectStore` on an empty dir string MUST return `ErrInvalidInput`. On a missing or non-store directory it MUST return an error matching `ErrStoreIO` and create nothing. On an earlier-format store it MUST return `ErrKindGenesisMismatch`, and on a corrupt store an error matching `ErrCorruptStore`.
  Priority: High | Status: Verified | Verification: Test
- **FR-005**: `InspectStore` MUST ignore a torn final manifest line, returning the committed edits before it.
  Priority: Medium | Status: Verified | Verification: Test

## 4. Non-Functional Requirements

- **NFR-001**: The exported API surface MUST NOT exceed 44 top-level exported declarations, superseding the 40 cap in earlier PRDs for this operation and its three returned metadata types. Struct fields do not count.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-002**: No source file MUST exceed 600 lines, verified by line count at each release.
  Priority: Medium | Status: Verified | Verification: Inspection

## 5. Success Criteria

### Functional Validation

- [x] `InspectStore` on a closed durable store returns format 4, recorded limits, correct hash mode, the contract list, and seal and fork edits in order.
- [x] `InspectStore` succeeds while a writer DB holds the same store open, and store files are byte-identical before and after inspection.
- [x] `InspectStore` on an empty dir string returns `ErrInvalidInput`. On an existing empty directory it returns `ErrStoreIO` and leaves the directory empty.
- [x] `InspectStore` on a genuine format-3 store matches `ErrKindGenesisMismatch`.

### Operational Validation

- [x] `gofmt -l .` reports nothing, `go vet ./...` passes, and `go test ./...` passes.
- [x] Exported declaration count stays at or under 44 and no source file exceeds 600 lines.

## 6. Assumptions

- Inspection covers durable stores only. In-memory stores have no directory to inspect. A `DB` method variant is out of scope because manifest edits are not retained by an open DB handle, so a method would return a different, poorer shape than the directory read.
- Genesis contract field-level metadata stays in the genesis payload. `InspectStore` returns contract name, version, and hash only, matching what a session picker needs.
- A writer may be appending while inspection runs. Manifest reads tolerate a torn final line, and genesis reads use the already-committed genesis cell, so inspection returns a snapshot of committed metadata rather than blocking the writer.
- The 44 cap supersedes the 40 cap from PRD 002 onward readings of NFR-001 in earlier PRDs. Those PRDs stand as historical records of their releases.

## 7. Out of Scope

- A `Metadata` method on an open `DB`.
- Leaf position, next position, or live cell counts in the returned metadata. Those need a cell replay, which inspection deliberately avoids.
- Creating, repairing, or migrating a store found by inspection.
- Listing session stores under a parent directory. The caller owns directory discovery.

## 8. Dependencies

- PRD 002 genesis read paths and unified errors (`specs/prd/002-genesis-contracts-levels.md`).
- PRD 004 format 4 genesis record and legacy-format rejection (`specs/prd/004-optional-hash-sequence.md`).
- PRD 007 platform file handling (`specs/prd/007-cross-platform-lock.md`).
- Numbering and frontmatter conventions in `specs/SPECS.md`.

## 9. Open Questions

None. Decisions settled with the requester on 2026-12-12: inspection is read-only metadata through a lock-free directory read, returning genesis facts plus manifest edits so fork relations between levels stay visible to a harness.
