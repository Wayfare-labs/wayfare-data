# ADR 0002: what a record is once the core rotates its chain

Status: **accepted** on 2026-12-08, implemented in `internal/ingest`.

## Context

`runstore.FileStore.Rotate` at `5c6f4fe` runs when a chain is longer than 366
records. It drops the oldest and re-seals every survivor: the new first record
gets the genesis `prev_hash`, so every later `hash` changes. `seq` and measured
fields stay. After a corridor first rotates, each further sweep changes every
hash in its file.

So a record's `hash` is not a lasting name for it.

## Decision

1. A record is identified by corridor and `seq`. Two copies are the same record
   if every field but `prev_hash` and `hash` is equal.
2. A source that disagrees with an archived record stops the whole run. Nothing
   is overwritten and no corridor is written.
3. Only records above the archive's newest `seq` are added.
4. A new record whose `prev_hash` is the archive's newest hash is copied byte for
   byte. Otherwise it is sealed onto that hash with the core's `Seal`.
5. If the source begins above the next expected `seq`, the missing numbers are
   written to provenance as a gap and a new chain directory is started.

Rule 4 needs no test for "has the core rotated". Before rotation records link and
are copied; after it they do not and are re-sealed. Provenance records both
hashes either way.

## Rejected

- Copying the core's re-sealed window over the archive: rewrites history.
- Detecting rotation first and switching mode: a second rule that can disagree
  with the linking one.
- Keeping one chain across a gap: a verifier could not tell the gap from a
  removed record.

## Evidence

Tests in `internal/ingest`, built with the core's own `Append` and `Rotate`:
`TestIngestAfterCoreRotationResealsInArchiveTerms`,
`TestIngestRecordsGapWhenWindowBeginsAboveTip`,
`TestIngestStopsOnContentMismatchSameSeq`, `FuzzIngestAcrossRotations`.
`TestResealReproducesTheCoresBytes` in `internal/corecheck` shows that sealing a
record onto its own predecessor changes nothing.

Rehearsed locally on 2026-12-08 on real data, nothing published:

| Input | Result |
|---|---|
| `f870473`, then `67f814f`, then `bc76f49` | 988, 5, 15 records added; all 8 chain files identical to `bc76f49` |
| `bc76f49` rotated to 100 records, over an archive of `f870473` | 20 added, all re-sealed, no gap |
| the same rotated to 2 records | 10 added to `chain-0002`, 5 gaps declared |

## Limit of rule 1

Corridor and `seq` are not unique across the core's refs. USDC-NGNT `seq` 1 on
`main` and on `automation/measure` are different records
([findings](../findings-for-core.md)). The archive keeps the first it sees and
refuses the other.

## When the first rotation is due

From the data at `67f814f`:

```sh
python3 -I scripts/measure_core_data.py PATH/TO/data
```

| Corridor | Records | Estimate at observed rate | Earliest at full schedule |
|---|---|---|---|
| GHSC, KESC, NGNC | 146 | 2027-03-25 | 2027-01-31 |
| EURMTL, ZARZ | 144 | 2027-03-26 | 2027-01-31 |
| NGNT, PYUSD, USDZ | 7, 130, 130 | unknown: no longer being recorded | unknown |

"Observed rate" is 2.03 records per corridor per day over the last 14 days of the
data, about half the scheduled four. Use the earliest date for planning.

## Consequence of missing it

Records dropped from the unmerged branch are not kept by anything reachable
([ADR 0001](0001-delivery-is-a-pull.md)).
