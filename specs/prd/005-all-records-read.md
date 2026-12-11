---
name: All records read
description: One All read returning every indexed record in append order across branches and levels, with leaf-path, consumed, and key-prefix options, replacing the narrower Iter read.
status: complete
tasks:
  - specs/tasks/T05-all-records-read.yml
authored:
  - bluespada
createdAt: 2026-12-11T11:54:02Z
updatedAt: 2026-12-11T12:30:56Z
---

# PRD: All records read

**Spec ID**: `005-all-records-read`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

The store gains one records read, `All`, that returns cloned cells in ascending append order. By default it returns every indexed record in the store, across fork branches, levels, sealed segments, and the active segment, including genesis, fork, position, key-value, consume, and custom-kind cells. Options restrict the walk to the current leaf path, include or exclude consumed (dead) cells, and filter key-value cells by key prefix. `All` replaces the narrower `Iter` read, which returned only key-value cells on the leaf path, so the exported surface does not grow.

## 2. Problem Statement

### Current State

The only enumeration read is `Iter`, which returns key-value cells on the current leaf path matching a key prefix. It cannot return custom-kind or structural records, cannot return records on forked-away branches or in other levels, and has no consumed-cell option, so it includes consumed cells while `Get` and `Find` exclude them by default. A caller who needs every record in the store must reconstruct history through `Find` on the leaf path, which still cannot see other branches.

### Desired State

One `All` read returns every indexed record in append order by default. A leaf-path option reproduces the old `Iter` walk scope. A consumed option matches `Get` and `Find` behavior. A prefix option preserves the old key-filtered key-value listing. `Iter` and its options type are removed in the same change, keeping the exported declaration count unchanged in an unreleased breaking format era.

### Business Impact

Benefits: backup, audit, compaction, and session-inspection callers can read the whole store history in one call, including forked branches that the leaf path hides, with dead-cell handling consistent across reads. Risks if not delivered: callers keep assembling partial histories from leaf-path reads and missing branch records entirely.

## 3. Functional Requirements

- **FR-001**: `All` MUST return cloned indexed cells in ascending append order across all branches, levels, sealed segments, and the active segment by default, including genesis and structural kinds.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: With the leaf-path option set, `All` MUST return only ancestors of the current leaf, in ascending append order, walking parent links across levels.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: `All` MUST exclude consumed cells by default and MUST include them when the consumed option is set, in both scopes.
  Priority: High | Status: Verified | Verification: Test
- **FR-004**: With a non-empty key prefix, `All` MUST return only key-value cells whose key carries the prefix, skipping key-value cells whose payloads do not parse. With an empty prefix, `All` MUST return every kind in scope.
  Priority: High | Status: Verified | Verification: Test
- **FR-005**: `All` on a closed DB MUST return an error matching `ErrDBClosed`. The former `Iter` read and its options type MUST be removed, with in-repo callers migrated to `All`.
  Priority: Medium | Status: Verified | Verification: Test

## 4. Non-Functional Requirements

- **NFR-001**: The exported API surface MUST NOT exceed 40 top-level exported declarations. Replacing `Iter` and its options type with `All` and its options type MUST keep the count unchanged.
  Priority: High | Status: Verified | Verification: Inspection
- **NFR-002**: No source file MUST exceed 600 lines, verified by line count at each release.
  Priority: Medium | Status: Verified | Verification: Inspection
- **NFR-003**: Release benchmarks MUST keep in-memory Get under 100 microseconds per operation and text Find under 50 milliseconds per query. The renamed all-records benchmark MUST keep reporting over the 10,000-cell fixture.
  Priority: Medium | Status: Verified | Verification: Test

## 5. Success Criteria

### Functional Validation

- [x] `All` with no options returns genesis, branch, fork, and leaf records in append order after a fork, including records off the current leaf path.
- [x] `All` with the leaf-path option returns only leaf ancestors after a fork.
- [x] `All` excludes a consumed cell by default and includes it with the consumed option.
- [x] `All` with a key prefix returns matching key-value cells across branches, and with the leaf-path option only on-branch matches; malformed key-value payloads are skipped in prefix mode.
- [x] `All` on a closed DB matches `ErrDBClosed`, and no `Iter` symbol remains in the exported API.

### Security Validation

- [x] No new error path returns an unmatchable failure: the closed-store failure reuses `ErrDBClosed`.

### Performance Validation

- [x] Release benchmarks meet the Get and Find targets in NFR-003, and the renamed all-records benchmark still counts the 10,000-cell fixture.

### Operational Validation

- [x] `gofmt -l .` reports nothing, `go vet ./...` passes, and `go test ./...` passes.
- [x] Exported declaration count stays at or under 40 and no source file exceeds 600 lines.

## 6. Assumptions

- All-levels means every indexed record in append order (`db.order`), spanning sealed segments, the active segment, and fork branches. Quarantined orphan cells loaded from corrupt hand-made files are not indexed records and stay excluded, as they are unreachable through the public append paths. Quarantined cells also apply no consumes effects on load.
- The library is unreleased in the format 4 era, so removing `Iter` in the same breaking window as the string sequence change is acceptable.
- Returned cells are clones, matching `Iter` and `Find`, so caller mutation cannot corrupt the store.

## 7. Out of Scope

- Pagination, streaming, or limit options on `All`; callers slice the returned clones.
- A kind filter on `All`; `Find` already filters by kind on the leaf path.
- Returning quarantined orphan cells or raw segment lines.
- Bulk deletion or compaction built on `All`; compaction stays caller-run.

## 8. Dependencies

- PRD 004 format 4 era and string sequence (`specs/prd/004-optional-hash-sequence.md`).
- PRD 001 leaf-path, key-value, and consumed semantics (`specs/prd/001-dsess-minimal-library.md`).
- PRD 002 consumed-aware read options (`specs/prd/002-genesis-contracts-levels.md`).
- Numbering and frontmatter conventions in `specs/SPECS.md`.

## 9. Open Questions

None. All decisions were settled with the requester on 2026-12-11: merge `Iter` into `All` instead of adding a second read, because `Iter` is the leaf-path key-value special case of `All` and the exported surface is at its 40-declaration cap. Options are a leaf-path restriction, a consumed-inclusion flag matching `Get` and `Find`, and the existing key-prefix filter.
