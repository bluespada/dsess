# Specs

Conventions and glossary for the `specs/` tree. Living document — update in place, no status of its own.

## Directory layout

```
specs/
├── SPECS.md                 conventions and glossary (this document)
├── DESIGNS.md               central design document
├── designs/                 per-context design documents
├── prd/                     one PRD per spec
├── tasks/                   task files, one per phase or wave
└── decisions/               one decision record per decision
```

Directories are created when the first artifact of that kind lands. `prd/` and `tasks/` exist; `DESIGNS.md` and `designs/` are not yet created.

## Numbering and naming

- Spec: `NNN-slug`, zero-padded, allocated from the highest existing number.
- A spec's PRD is `specs/prd/NNN-slug.md`; the number and slug match everywhere, including the branch.
- Task file: `specs/tasks/TNN-group-slug.yml`.
- Decision record: `specs/decisions/DNN-decisions.md`.
- Design document: `specs/designs/context-designs.md`, named for the context, not a spec number.

## Frontmatter rules

- PRD carries: name, description, status, tasks, authored, createdAt, updatedAt.
- Task file carries: name, description, content, status, dependsOn, goals, authored, createdAt, updatedAt.
- Decision record carries: name, description, status, authored, createdAt, updatedAt.
- Design docs and SPECS.md carry no frontmatter.
- Timestamps are ISO-8601 UTC. `createdAt` is written once, `updatedAt` moves on every write.
- `authored` is appended to, never replaced.

## Status vocabulary

- `draft` — written, not settled.
- `pending` — settled, awaiting or undergoing work.
- `complete` — done and verified against its own criteria.
- `canceled` — will not be done; the reason is recorded.

## Dependencies (updated 2026-12-10)

- External modules are limited to `lukechampine.com/blake3` for BLAKE3 hashing and `github.com/google/uuid` for UUIDv7 level/session identifiers, pinned in `go.mod` when adopted.
- No other external module may be added without a spec change first.
- `go.mod` carries exactly those two pinned `require` directives (PRD 002 NFR-001).

## Open conventions

- Whether a `codereviews/` directory belongs in the layout is undecided; it is adopted when the first code-review artifact lands, and recorded here then.

## Glossary (updated 2026-12-11)

- FR: functional requirement, in a PRD.
- NFR: non-functional requirement, in a PRD.
- PRD: product requirements document.
- ADR: architecture decision record.
- DNN: a decision record number under `specs/decisions/`.
- TNN: a task group number under `specs/tasks/`.
- goal: a task's finish condition; all goals holding means `complete`.
- hotspot: a file only one task may write.
- cell: one immutable entry unit in a dsess store, written as one JSON object; cells form the tree.
- ref: a cell's identity, by which other cells and callers name it.
- leaf: the cell at the current position; new cells append as its children.
- genesis cell: the position 0 cell carrying a store's birth facts (format era, seal limits, payload limit, sequence mode, and the canonical contract set with name, version, field metadata, and hash). Its sequence string is `"0"` in numeric mode and its chained digest in hash mode, where its prev-hash link is the zero hash.
- sequence mode: the per-store choice recorded in genesis between the BLAKE3 hash chain (default) and plain numeric decimal sequencing with no hashing.
- contract: a declared kind shape (name, version, prototype-derived field metadata, optional verifier) supplied in open options and recorded in genesis.
- kind: a registered cell type whose verifier decides whether a payload may be appended.
- level: one segment JSONL file named by its own UUIDv7 level id, sequenced by manifest order.
- fork: sealing the current segment and starting a new level at a source cell, carrying a snapshot or replacement contract set.
- segment: a sealed JSONL file holding a contiguous range of cells, closed by a trailer line.
- seal: closing the active segment; automatic at the configured cell/byte limits, or on demand.
- Set / Get / Find / All: write a key's JSON value, read its current value on the leaf path, query cells by text, prefix, or kind, and return records in append order across branches and levels unless the leaf-path option is set.
