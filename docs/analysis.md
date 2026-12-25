# What the reports say

`python3 -m wfanalysis coverage|gaps|observations DIR` prints JSON. `DIR` is an
archive or a directory of chain files. Run `wfdata verify-archive` or
`wfdata verify` on it first: these reports do not check hashes
([ADR 0006](adr/0006-go-for-integrity-python-for-analysis.md)).

A value that cannot be computed is `null` with a reason beside it, never `0`.
Input the loader would have to guess about stops the run with exit code 1.

## Coverage and gaps

| Field | Meaning |
|---|---|
| `corrections` | Errata. Counted in `records`, but not measurements, so they never close a gap. |
| `missing_seq` | Sequence numbers the files do not hold, from 1. A file the core has rotated is missing its start. |
| `out_of_order` | Measurements stamped earlier than the one before. Reported, never sorted. The median and maximum spacing are then `null`. |
| `gaps` | Spacings over 12 hours: twice the core's `monitor.DefaultInterval` of 6 hours. |

A gap says that no record exists for that time. The records do not say which
sweeps were attempted, so no uptime or completeness figure can be made from them.

## Observations

Reported for `floor_loss_pct`, `worst_loss_pct` and `reference.divergence_pct`, one
corridor at a time. Corridors share issuers and rate providers, so adding their
counts together would be wrong.

| Field | Meaning |
|---|---|
| `n` | Readings with a value. |
| `unusable` | Measurements without one, such as a corridor with no market. |
| `corrected` | Readings a later erratum names. Left out of `n`. |
| `pairs` | Neighbouring readings the correlation was computed from. |
| `rho` | Correlation of each reading with the next. |
| `n_eff` | `n(1 - rho)/(1 + rho)`: how many independent readings these are worth. |
| `reaches_floor` | Whether `n_eff` is at least 100, the core's floor for testing a trend. |

`reaches_floor: true` would mean the test may be run. It says nothing about the
result, and this repository publishes no trend.

Choices that change the numbers:

- Readings either side of a gap are not neighbours, and `rho` is averaged over
  the pairs that are left.
- A negative `rho` does not raise `n_eff` above `n`.
- Only the next reading is considered. A series with a daily or weekly cycle can
  be worth less than `n_eff` says.
- `rho` from a short series is itself uncertain. No interval is given.
- A series where every value is equal has no `rho`, so no `n_eff`.

## Not run on real data

Every number in the tests comes from invented records. The real ones cannot be
committed until [ADR 0005](adr/0005-provider-rates.md) is settled.
