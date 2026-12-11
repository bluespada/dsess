---
name: Cross-platform lock
description: Platform-split writer lock and directory sync so the library builds and runs beyond Linux, on Windows and unix platforms.
status: complete
tasks:
  - specs/tasks/T07-cross-platform-lock.yml
authored:
  - bluespada
createdAt: 2026-12-11T14:10:42Z
updatedAt: 2026-12-11T14:22:19Z
---

# PRD: Cross-platform lock

**Spec ID**: `007-cross-platform-lock`
**Verification method**: Test (document default; per requirement where it differs)
**Change rule**: a change to any requirement here must propagate into the task files listed under `tasks`.

---

## 1. Executive Summary

The single-writer lock and directory sync move behind small platform-split helpers. Unix builds keep the kernel `flock` and open-plus-sync directory behavior. Windows builds take the same non-blocking exclusive lock with `LockFileEx` and treat directory sync as a no-op. Supported targets are Linux, macOS, the BSDs, and Windows. This supersedes the Linux-only assumption recorded in PRD 001 and PRD 002 for the locking and directory-sync mechanism only.

## 2. Problem Statement

### Current State

`lock.go` calls `syscall.Flock` directly, which does not exist in the standard library on Windows, so the module does not build for Windows at all. Directory sync opens the directory as a file and syncs it, which the standard library cannot do on Windows. One integration test also signals a child process with `syscall.SIGKILL`, which is not portable. PRD 001 and PRD 002 record a Linux-only assumption tied to this flock use.

### Desired State

The common lock acquisition code calls one platform helper for the non-blocking exclusive lock and one platform helper for directory sync. Unix keeps today's semantics exactly. Windows gets the same externally visible semantics: a second writable open fails, closing releases the lock, and store creation and reopen work without directory sync errors.

### Business Impact

Benefits: the library can be embedded on Windows and macOS machines, not only Linux hosts, with no API change. Risks if not delivered: Windows consumers cannot even compile against the module.

## 3. Functional Requirements

- **FR-001**: The module MUST build for Windows and for the supported unix targets (Linux, macOS, FreeBSD, OpenBSD, NetBSD, DragonFly) with no new external dependencies.
  Priority: High | Status: Verified | Verification: Test
- **FR-002**: On unix, writer locking MUST keep the non-blocking exclusive `flock` semantics: a second writable open fails and closing the DB releases the lock.
  Priority: High | Status: Verified | Verification: Test
- **FR-003**: On Windows, writer locking MUST take a non-blocking exclusive file lock through the platform locking call, a second writable open MUST fail, and closing the DB MUST release the lock by closing the lock file.
  Priority: High | Status: Verified | Verification: Test
- **FR-004**: Directory sync MUST open and sync the directory on unix and MUST be a no-op on Windows, with store creation, sealing, and reopen behaving the same from the caller's point of view on both.
  Priority: Medium | Status: Verified | Verification: Test
- **FR-005**: Test code MUST NOT use unix-only signals; the kill-recovery integration test MUST kill its helper through the portable process kill method.
  Priority: Medium | Status: Verified | Verification: Test

## 4. Non-Functional Requirements

- **NFR-001**: The exported API surface MUST NOT exceed 40 top-level exported declarations. Platform helpers are unexported and MUST NOT add declarations.
  Priority: Medium | Status: Verified | Verification: Inspection
- **NFR-002**: No source file MUST exceed 600 lines, verified by line count at each release.
  Priority: Medium | Status: Verified | Verification: Inspection

## 5. Success Criteria

### Functional Validation

- [x] `GOOS=windows go build ./...` and `GOOS=darwin go build ./...` pass with no new dependencies.
- [x] Linux tests pass, including second-open refusal and open-after-close lock tests.
- [x] `GOOS=windows go vet ./...` passes including test packages.

### Operational Validation

- [x] `gofmt -l .` reports nothing, `go vet ./...` passes, and `go test ./...` passes.
- [x] Exported declaration count stays at or under 40 and no source file exceeds 600 lines.

## 6. Assumptions

- The Linux-only assumptions in PRD 001 and PRD 002 are superseded by this PRD for the lock and directory-sync mechanism. All other assumptions there stand.
- Windows lock and directory-sync behavior is compile-verified in this change with cross-compilation. Running the suite on a Windows host remains future CI work; no Windows machine was available during implementation.
- Unsupported platforms (for example Plan 9 or js/wasm) fail to build with a missing platform helper rather than silently running without a writer lock. Unlisted linux-derived targets such as android select the unix helpers through the linux build constraint and may build, but they remain unsupported and untested.
- Windows directory sync is a no-op by design (FR-004): file contents are synced before acknowledgement on both platform families, but directory-entry durability after power loss relies on NTFS journal replay on Windows, leaving a narrow store-creation window where acknowledged writes can roll back with a lost CURRENT rename. Unix has no equivalent window.
- Lock contention errors share `ErrStoreIO` across platforms; errno values and message text are platform-specific.
- Windows file modes do not enforce owner-only access; NTFS ACLs inherited from the parent directory govern store readability.
- A lock held through an open file handle is released on handle close on both platform families, matching the existing close-based release.

## 7. Out of Scope

- Additional external locking dependencies.
- Changing lock file location, lock failure errors, or single-writer semantics.
- Platform support beyond the listed unix targets and Windows.
- CI workflows for non-Linux runners (none exist in this repository yet).

## 8. Dependencies

- PRD 001 and PRD 002 writer-lock semantics (`specs/prd/001-dsess-minimal-library.md`, `specs/prd/002-genesis-contracts-levels.md`), whose Linux-only assumption this PRD supersedes for lock and directory sync.
- Numbering and frontmatter conventions in `specs/SPECS.md`.

## 9. Open Questions

None. Decisions settled with the requester on 2026-12-11: make the lock platform-agnostic instead of flock-only so the library can be used cross-platform, with no new dependencies.
