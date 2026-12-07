# Retention and size

Nothing is retained here yet (see [licensing.md](licensing.md)). These numbers
describe the core's data, to plan for keeping it.

## Measured

Core `automation/measure` at `67f814fbe4a3d844b88e2e88a4134160f29e15ab`, newest
record 2026-12-06T23:42:38Z.

```sh
python3 -I scripts/measure_core_data.py PATH/TO/data
```

| Measure | Value |
|---|---|
| Records | 993, 10,627,174 bytes |
| Mean record, last 14 days of data | 11,198 bytes |
| Snapshot directories | 931 |
| Snapshot files | 19,890 |
| Snapshot bytes (file contents) | 58,873,009 |
| Mean snapshot | 63,236 bytes |

All snapshots in one gzip tar were 14,170,916 bytes
(`tar -C data -czf snapshots.tar.gz snapshots`). That figure depends on the tar
and gzip versions.

## Projected growth

Five corridors had a record in the last day of the data. The projection assumes
that number and the sizes above stay as they are, which the history does not
promise: the corridor set has already changed once.

| Rate per corridor | Records | Snapshots, uncompressed |
|---|---|---|
| Observed over 14 days (2.03 a day) | 41 MB a year | 234 MB a year |
| Full schedule (4 a day) | 82 MB a year | 462 MB a year |

## Intended policy (planned, not yet in force)

Never delete, rotate or rewrite an archived record. Keep snapshots out of Git
history, because they are most of the growth.
