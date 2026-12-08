# Contract with the core

What this repository takes from
[Wayfare-labs/wayfare](https://github.com/Wayfare-labs/wayfare), and what breaks
if it changes. The maintainer owns this contract.

## The pin

`github.com/Wayfare-labs/wayfare v0.0.0-20261202105224-5c6f4fe626cc`, which is
commit `5c6f4fe` of `main`. The core has no tags. Never pin a branch.

## What is relied on

All imports of the core outside tests are in `internal/corecheck`.

| From the core | Relied on for | Test |
|---|---|---|
| `runstore.Open` | judging hashes and links | `TestTamperedChainsAreRejected`, `TestDriftCoreCommand` |
| `runstore.Record`: its fields and their order | decoding; comparing two copies of a record | `TestPinnedCoreStillWritesTheSameBytes` |
| a stored line is `json.Marshal` of the record | rejecting content outside the hash | same, and `TestFullRecordFixtureVerifies` |
| `Record.Seal` | re-sealing after rotation | `TestResealReproducesTheCoresBytes` |
| `runstore.Version` 6, `LegacyVersion` 1 | which records are accepted | `TestCoreRecordVersionRangeUnchanged` |
| `runstore.GenesisPrevHash`, `FileExt` | chain start, file names | `TestDriftCoreConstants` and the ingest tests |
| `MaxWindow` 366 | when records leave the core | `TestDriftCoreConstants` |
| `monitor.DefaultInterval`, six hours | cadence in projections | `TestDriftCoreConstants` |
| `ClockSkewTolerance`, two minutes | why an earlier stamp is a note, not an error | `TestDriftCoreConstants` |
| `measure.yml`: branch `automation/measure`, `data/`, force push, rotation each sweep | what the ingest reads and why | `TestDriftMeasureWorkflow`, `TestDriftDefaultRefIsTheCoresMeasureBranch` |
| `wayfared -verify-store`, `-export` and their exit codes | a second reader a stranger can use | `TestDriftCoreCommand` |

Tests that rebuild records use the core's `Append` and `Rotate`.

Planned and not yet relied on: `VerifySnapshots`, `TransitionsFromRecords`, the
measurability functions, and the snapshot format `wayfare.snapshot` version 1.

## What these tests cannot see

- **A change after the pin.** A pinned dependency does not move, so everything
  stays green until someone bumps it. Look ahead with:

  ```sh
  make drift REF=main     # or a commit or tag; needs the network
  ```

  Nothing runs this on a schedule.
- **A change in behaviour with the same shape.** A weaker check inside
  `runstore.Open` would pass unless one of the tamper cases happens to cover it.
- **The workflow on the core's live branch.** The test reads `measure.yml` as it
  was at the pin, and matches text, not meaning.
- **The record's meaning.** A field that keeps its name and changes its unit
  passes everything.

## Changing it

1. A core pull request that touches the table above says so, with a
   "wayfare-data impact" line.
2. Before it merges, run `make drift REF=<its commit>` here.
3. Bump the pin here in its own pull request: `go.mod`, `corecheck.CorePin`, this
   page, and `make fixtures` only if the bytes were meant to change. A changed
   fixture means archived records may no longer match, which needs an ADR.

The core does not yet check anything from this side. The
[proposed pull request](core-drift-test.md) would.
