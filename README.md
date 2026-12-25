# wayfare-data

The measurement history behind Wayfare, kept where nobody has to trust a server to
check it.

**Status: pre-alpha. Nothing is archived yet.**

## What it is for

[Wayfare](https://github.com/Wayfare-labs/wayfare) measures payment corridors on a
schedule and writes each result into a hash-chained file per corridor. This
repository is meant to keep a public, append-only copy of those records, with
tooling to verify it, report its gaps and count how many observations it holds.
What exists: a verifier for chain files, an ingest that adds new records to an
archive, a check of a whole archive, and reports of its coverage, gaps and
observation counts. What does not: a published archive and a scheduled ingest.

The need, as observed on 2026-12-06 at core `main` `5c6f4fe` and branch
`automation/measure` `f870473`:

- `main` holds 4 records, one for each of 4 corridors.
- `automation/measure` holds 988 records across 8 corridors, and all 8 chains
  pass `wayfared -verify-store`.
- That branch is rewritten and force-pushed by the core's `measure` workflow on
  every sweep that produces records.
- The core keeps at most 366 records per corridor in `data/`
  (`runstore.MaxWindow`); older ones are dropped from the file.

The commands behind these counts are in the
[session note](docs/sessions/2026-12-06-m0-scaffold.md).

## What it is not

- Not a measurement system. It will never call Horizon or produce a record.
- Not a database, an API or a server.
- Not a price feed or a settlement input. Records are past observations and may
  be stale or wrong.
- Not a forecast. It will publish no trend, regime or probability.
- Not a correctness warranty. A chain that verifies shows the records are
  consistent with each other, not that any measurement was right.
- Not an uptime monitor. The records do not say which sweeps were attempted.

## Limitations today

- No archive is published and nothing runs the ingest on a schedule.
- A pass cannot show that records were removed or rewritten unless there is an
  earlier copy to compare with (`verify-archive -previous`).
- Test chains are synthetic. Real records are not committed, because they carry
  rates from a provider whose terms forbid redistribution
  ([docs/human-steps.md](docs/human-steps.md)).
- The core has no tags, so it is pinned by commit.

## Quick start

Needs Go. `go.mod` names the version; with `GOTOOLCHAIN=auto` (the default) an
older Go downloads it.

```sh
git clone https://github.com/Wayfare-labs/wayfare-data.git
cd wayfare-data
go build ./...
make test
make verify  # checks the synthetic chains; DIR=path checks your own
```

The reports are a separate Python package, 3.12 or newer, with nothing to
install:

```sh
cd analysis
PYTHONPATH=src python3 -m wfanalysis coverage ../testdata/core-window-synthetic
```

`gaps` and `observations` work the same way. What each number means, and what it
does not, is in [docs/analysis.md](docs/analysis.md).

What is checked is listed in
[docs/archive-format.md](docs/archive-format.md), and what cannot be defended
against in the [threat model](docs/threat-model.md).

## Relation to the core

[Wayfare-labs/wayfare](https://github.com/Wayfare-labs/wayfare) takes the
measurements and defines the record format. This repository imports the core's
`runstore` package, so that hashing and chain verification are the core's own
code rather than a second implementation of it. What is relied on, and which test
watches it, is in the [contract](docs/contract-with-wayfare.md).

## Contributing

Start with [docs/first-15-minutes.md](docs/first-15-minutes.md): clone, run the
tests, break a chain and see it rejected, then how to send a change.

## Licence

Code is [Apache-2.0](LICENSE). No data is published here yet, and no data
licence has been chosen.
