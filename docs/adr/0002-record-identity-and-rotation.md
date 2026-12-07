# ADR 0002: what a record is once the core rotates its chain

Status: **draft**. The rule is to be settled and tested when the ingest is built.

## Context

`runstore.FileStore.Rotate` at `5c6f4fe` runs when a chain is longer than 366
records. It drops the oldest and re-seals every survivor: the new first record
gets the genesis `prev_hash`, so every later `hash` changes. `seq` and measured
fields stay. After a corridor first rotates, each further sweep changes every
hash in its file.

So a record's `hash` is not a lasting name for it.

## Proposed rule

A record is identified by corridor, `seq` and its content with `prev_hash` and
`hash` blanked. The archive copies lines unchanged until the core rotates, and
afterwards seals new records onto its own tip with the core's `Seal`.

The step this rests on is that the core's `ComputeHash` reproduces a stored hash
from a stored record. On 2026-12-07 it did for all 993 records at
`automation/measure` `67f814f`, since `wfdata verify` passed and it checks
exactly that.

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
