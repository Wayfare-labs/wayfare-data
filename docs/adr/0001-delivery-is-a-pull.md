# ADR 0001: this repository pulls records from the core

Status: **accepted** on 2026-12-08 for reading and commit policy. The scheduled
workflow that would do it is not built, and cannot publish until
[ADR 0005](0005-provider-rates.md) is settled.

## Context

Read from core `main` `5c6f4fe626cc4c59008d40cb497b0183f27a62a0` and its
`automation/measure` branch.

- `.github/workflows/measure.yml` runs every six hours, adopts the `data/` on
  `automation/measure`, appends, then force-pushes the branch as one commit on
  top of `main`.
- Merging that branch to `main` is a separate, manual step. On 2026-12-06 `main`
  had one record each for NGNC, GHSC, KESC and NGNT, and none for the other four
  corridors.
- The workflow's header says records dropped by rotation remain in git history.
  For records that exist only on `automation/measure` that does not follow: each
  push replaces the previous commit, so nothing reachable keeps a dropped record.

## Options

- **A. The core pushes here from `measure.yml`.** Needs a token with write access
  to this repository stored in the core, and a core change. Rejected.
- **B. A scheduled workflow here reads the core.** Reading a public repository
  needs no secret. Writes stay inside this repository. **Chosen.**
- **C. Read the deployed API.** Rejected: according to the core's
  `docs/embedded-history.md` the instance serves history built into its image.
  VERIFY: that document and the API page limit have not been re-read.

## What is read

`data/` at one commit, named by hash in each record's provenance. The refs are
tried in order: `automation/measure`, then `main`.

`main` is used **only when the branch does not exist**. A branch that exists and
fails verification stops the run. Falling back would end in success while the
newest records were broken.

If the branch is rewritten between runs, nothing special happens: records are
matched by corridor and `seq`, not by commit. A rewrite that changed an archived
record stops the run.

## Commits

One commit per run that adds records, covering all corridors, with the summary
`wfdata ingest` prints as its message. No commit when nothing is new. No force
push, squash or rebase on `main`. A commit per record would be noise, and daily
batches would leave records unpreserved for longer.

## Core pin

`github.com/Wayfare-labs/wayfare v0.0.0-20261202105224-5c6f4fe626cc`, obtained
with:

```sh
go get github.com/Wayfare-labs/wayfare@5c6f4fe626cc4c59008d40cb497b0183f27a62a0
```

At this commit `runstore.Version` is 6 and `runstore.LegacyVersion` is 1.

## Open

Whether the ingest identity can push to `main` under a branch ruleset. If it
cannot, the fallback is one standing pull request, which someone has to merge.
