# Steps only the maintainer can take

In order of urgency. State as of 2026-12-07. Step 4 decides whether the archive can exist in its planned
form.

## 1. Back up the measurement branch now

The records are not copied here yet, and the only reachable copy of most of them
is a branch that is force-pushed every six hours. A tag keeps one state of it
reachable. In a clone of the core:

```sh
git fetch origin automation/measure
git tag measure-backup-2026-12-06 f87047358eb23f80154a611c2f33cfa990f8ab89
git push origin measure-backup-2026-12-06
```

No core workflow at `5c6f4fe` triggers on a tag push. This is a stopgap and does
not include records measured after that commit.

Do not delete or rewrite `automation/measure` until the first ingest here has
been verified. The core's workflow adopts from that branch, so coordinate any
change to it.

**Deadline:** a corridor file is cut to 366 records on the sweep that takes it to
367. The estimate of when is in [ADR 0002](adr/0002-record-identity-and-rotation.md).

## 2. Repository settings (needed before the first ingest)

The repository `Wayfare-labs/wayfare-data` exists. Still to do:

1. Allow `github-actions[bot]`, or a GitHub App, to write contents. Grant nothing
   else.
2. Add a ruleset on `main`: block force pushes and deletions; require the `ci-ok`
   check for pull requests; allow bypass only for the ingest identity. Do not
   require squash or rebase merges.
3. Restrict human changes to `archive/**` with a path rule, if the plan offers
   one.

## 3. Tag the core

Choose a core commit and tag it (for example `v0.1.0`), so the pin in `go.mod`
can name a tag. Until then the pseudo-version stays.

## 4. Settle the rate licence (blocks the first ingest)

ExchangeRate-API's terms forbid redistributing its data and its open endpoint
requires attribution. This affects the core today, not only this repository: its
public branches carry the mid rates, and its snapshots carry whole responses.
See [licensing.md](licensing.md).

1. Send the request at the end of that page, or decide another way
   ([ADR 0005](adr/0005-provider-rates.md)).
2. In the core, consider adding the required attribution link and correcting the
   attribution column in `docs/reference-providers.md`.

## 5. Choose a private channel for security reports

For example GitHub private vulnerability reporting. `SECURITY.md` will name it.

## Later

- Open a core pull request that notes in `docs/deployment.md` that records are
  preserved here.
- After the ingest workflow exists, run it once by hand and check that the commit
  appears and verification passes.
- Apply to Wave only after three weeks of real archive history, including at
  least six scheduled ingest commits. Say in the application that those commits
  are automated.
