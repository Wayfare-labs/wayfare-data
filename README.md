# wayfare-data

The measurement history behind Wayfare, kept where nobody has to trust a server to
check it.

**Status: pre-alpha. Nothing is archived yet.**

## What it is for

[Wayfare](https://github.com/Wayfare-labs/wayfare) measures payment corridors on a
schedule and writes each result into a hash-chained file per corridor. This
repository is meant to keep a public, append-only copy of those records, with
tooling to verify it, report its gaps and count how many observations it holds.
All of that is planned. At this commit the repository holds a scaffold and one
failing test.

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

- No archive, no ingest, no command-line tool.
- `corecheck.Verify` is not implemented, so `make test` fails on one test.
- The core has no tags, so it is pinned by commit.
- Whether the reference rates inside the records may be redistributed is
  undecided ([docs/human-steps.md](docs/human-steps.md)).

## Quick start

Needs Go. `go.mod` names the version; with `GOTOOLCHAIN=auto` (the default) an
older Go downloads it.

```sh
git clone https://github.com/Wayfare-labs/wayfare-data.git
cd wayfare-data
go build ./...
make test    # expected to fail: TestVerifyRejectsTamperedChain
```

## Relation to the core

[Wayfare-labs/wayfare](https://github.com/Wayfare-labs/wayfare) takes the
measurements and defines the record format. This repository imports the core's
`runstore` package, so that hashing and chain verification are the core's own
code rather than a second implementation of it.

## Contributing

Contributions are not open yet. A first-contribution guide is planned for after
the verifier exists.

## Licence

Code is [Apache-2.0](LICENSE). No data is published here yet, and no data
licence has been chosen.
