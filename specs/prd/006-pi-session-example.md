---
name: Pi session example
description: A runnable example importing a pi session JSONL file into a dsess store, reconstructing its entry tree across branches.
status: complete
tasks:
  - specs/tasks/T06-pi-session-example.yml
authored:
  - bluespada
createdAt: 2026-12-11T12:04:41Z
updatedAt: 2026-12-11T12:30:56Z
---

# PRD: Pi session example

**Spec ID**: `006-pi-session-example`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

A new example program under `examples/pi-session` imports a pi coding-agent session JSONL file into a fresh dsess store. It maps the documented pi entry types to typed dsess contracts, appends entries in file order, and uses rewind to follow pi parent links when the file branches, so the dsess tree mirrors the pi tree. With no argument it imports a small built-in synthetic session with invented data and prints the reconstructed current branch. With a file path argument it imports that file instead.

## 2. Problem Statement

### Current State

The bundled examples cover a todo list, a generic agent session task flow, and concurrent use. None shows importing an existing JSONL session log from another tool, and none shows branch reconstruction from an external tree format or reading the result back with `All` across branches.

### Desired State

A runnable example modeled on the pi session format documentation and the entry shapes found in local pi session files. The example uses only the public dsess API, bundles no real session data, and prints imported and skipped counts, the current branch entries, the total record count, and a text find count.

### Business Impact

Benefits: readers see the contracts, import, branch-handling, reopen, and `All` patterns in one program shaped like a real agent-tool log. Risks if not delivered: the closest real-world session format for this library stays undemonstrated.

## 3. Functional Requirements

- **FR-001**: The example MUST run with no arguments using built-in synthetic pi entries with invented ids, paths, models, and text, and MUST exit zero.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: With one file path argument, the example MUST import that pi session JSONL file instead of the synthetic entries. Extra arguments MUST fail.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: The example MUST use only the public dsess API and MUST declare contracts for the documented pi entry types it imports: session header, message, model change, thinking level change, usage, compaction, context edit, branch summary, custom, custom message, label, and session info.
  Priority: High | Status: Verified | Verification: Test
- **FR-004**: Import MUST append entries in file order, follow pi parent links by rewinding the dsess leaf to the already-imported parent when the current leaf differs, skip entries of unknown type or with an unknown parent, and count both imported and skipped entries.
  Priority: High | Status: Verified | Verification: Test
- **FR-005**: After import, the example MUST close and reopen the store, then print the current branch through a leaf-path `All` read, the total record count through a default `All` read, and a text find count.
  Priority: High | Status: Verified | Verification: Test
- **FR-006**: The example MUST NOT bundle or print data copied from any real session file. Local session files MAY inform entry types and key shapes only.
  Priority: High | Status: Verified | Verification: Inspection

## 4. Non-Functional Requirements

- **NFR-001**: The exported API surface MUST NOT exceed 40 top-level exported declarations. An example program MUST NOT change it.
  Priority: Medium | Status: Verified | Verification: Inspection
- **NFR-002**: No source file MUST exceed 600 lines, verified by line count at each release.
  Priority: Medium | Status: Verified | Verification: Inspection

## 5. Success Criteria

### Functional Validation

- [x] `go run ./examples/pi-session` exits zero, prints imported and skipped counts, prints the synthetic current branch, and prints total records including the dsess genesis and rewind records.
- [x] `go run ./examples/pi-session <synthetic-file>` exits zero on a hand-written pi-format file with a branch and an unknown entry type, counting the unknown entry as skipped.
- [x] The example builds under `go vet ./...` using only public API symbols.

### Operational Validation

- [x] `gofmt -l .` reports nothing, `go vet ./...` passes, and `go test ./...` passes.
- [x] Exported declaration count stays at or under 40 and no source file exceeds 600 lines.

## 6. Assumptions

- Pi entry shapes follow the upstream session format documentation checked on 2026-12-11, cross-checked against entry types and key sets in local session files without copying content.
- Message payloads are stored as the raw pi message object under an `any` contract field to preserve provider-specific message shapes without a growing struct.
- Import is a demonstration mapping, not a migration tool: unknown types and entries with unknown parents are skipped and counted, and dsess rewind records added during branch navigation are part of the imported store.

## 7. Out of Scope

- Writing pi session files back from a dsess store.
- Migrating or converting stores between formats.
- Bundling any real session file or real session text.

## 8. Dependencies

- PRD 001 examples (`specs/prd/001-dsess-minimal-library.md`).
- PRD 005 `All` read (`specs/prd/005-all-records-read.md`).
- Pi session format documentation in the pi upstream tree (`packages/coding-agent/docs/session-format.md`).

## 9. Open Questions

None. Decisions settled with the requester on 2026-12-11: base the example on the pi upstream schema and local session file shapes, keep the default run synthetic, and accept a file path argument for importing a real pi session file locally.
