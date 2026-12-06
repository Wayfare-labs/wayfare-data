# ADR 0001: this repository pulls records from the core

Status: **draft**. The decision is argued here and nothing implements it yet. It
is to be accepted or rejected when the ingest is built.

## Context

Read on 2026-12-06 from core `main` `5c6f4fe626cc4c59008d40cb497b0183f27a62a0`
and `automation/measure` `f87047358eb23f80154a611c2f33cfa990f8ab89`.

- `.github/workflows/measure.yml` runs every six hours, adopts the `data/` on
  `automation/measure`, appends, then force-pushes the branch as one commit on
  top of `main`.
- Merging that branch to `main` is a separate, manual step. `main` has one record
  each for NGNC, GHSC, KESC and NGNT, and none for the other four corridors.
- The workflow's header says records dropped by rotation remain in git history.
  For records that exist only on `automation/measure` that does not follow: each
  push replaces the previous commit, so nothing reachable keeps a dropped record.

## Options

- **A. The core pushes here from `measure.yml`.** Needs a token with write access
  to this repository stored in the core, and a core change. Not proposed.
- **B. A scheduled workflow here reads the core.** Reading a public repository
  needs no secret. Writes stay inside this repository. **Proposed.**
- **C. Read the deployed API.** Not proposed: according to the core's
  `docs/embedded-history.md` the instance serves history built into its image.
  VERIFY: that document and the API page limit have not been re-read.

## Core pin

`github.com/Wayfare-labs/wayfare v0.0.0-20261202105224-5c6f4fe626cc`, obtained
with:

```sh
go get github.com/Wayfare-labs/wayfare@5c6f4fe626cc4c59008d40cb497b0183f27a62a0
```

At this commit `runstore.Version` is 6 and `runstore.LegacyVersion` is 1. The
records on `automation/measure` use versions 1, 3, 4, 5 and 6.

## Open before acceptance

- Source order (`automation/measure`, then `main`) and what happens when the
  branch is rewritten between two reads.
- Commit policy for ingest runs.
- Whether the ingest identity can push under the branch ruleset.
