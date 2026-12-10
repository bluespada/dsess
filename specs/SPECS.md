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

Directories are created when the first artifact of that kind lands; today only this document exists.

## Numbering and naming

- Spec: `NNN-slug`, zero-padded, allocated from the highest existing number.
- A spec's PRD is `specs/prd/NNN-slug.md`; the number and slug match everywhere, including the branch.
- Task file: `specs/tasks/TNN-group-slug.yml`.
- Decision record: `specs/decisions/DNN-decisions.md`.
- Design document: `specs/designs/context-designs.md`, named for the context, not a spec number.

## Frontmatter rules

- PRD carries: name, description, status, tasks, authored, createdAt, updatedAt.
- Task file carries: name, description, content, status, dependsOn, goals, authored, reviewer, createdAt, updatedAt.
- Decision record carries: name, description, status, authored, createdAt, updatedAt.
- Design docs and SPECS.md carry no frontmatter.
- Timestamps are ISO-8601 UTC. `createdAt` is written once, `updatedAt` moves on every write.
- `authored` is appended to, never replaced.

## Status vocabulary

- `draft` — written, not settled.
- `pending` — settled, awaiting or undergoing work.
- `in-review` — PR open with a reviewer assigned; owned by the reviewer gate.
- `complete` — done and verified against its own criteria plus reviewer LGTM.
- `canceled` — will not be done; the reason is recorded.

## Open conventions

- Whether a `codereviews/` directory belongs in the layout is undecided; it is adopted when the first code-review artifact lands, and recorded here then.

## Glossary (updated 2026-12-10)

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
- genesis cell: the seq 0 cell carrying a store's birth facts (directory policy, quota, lock descriptor).
- kind: a registered cell type whose verifier decides whether a payload may be appended.
- segment: a sealed JSONL file holding a contiguous range of cells, closed by a trailer line.
- seal: closing the active segment; automatic at the configured cell/byte limits, or on demand.
- Set / Get / Find: the store's three operations — write a key's JSON value, read its current value on the leaf path, and query cells by text, prefix, or kind.
