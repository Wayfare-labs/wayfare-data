# Format

No archive is published here yet ([licensing](licensing.md)). The code that
writes and checks one exists.

## A chain file

`<CORRIDOR>.ndjson`: two asset codes in upper case joined by a hyphen, one record
per line as the core writes it ([the core's run store](https://github.com/Wayfare-labs/wayfare/blob/5c6f4fe626cc4c59008d40cb497b0183f27a62a0/docs/run-store.md)).
It passes only if:

1. it is a regular file with at least one record;
2. each line is byte for byte what the core's encoder produces for that record,
   with a record version from 1 to 6;
3. each record's `corridor` matches the file name;
4. `seq` rises by exactly one from line to line;
5. the core's reader accepts every hash and link, starting from the genesis hash.

`wfdata verify DIR` applies this to every chain file directly in `DIR`. It
accepts a missing newline after the last line, and reports a record stamped
earlier than the one before it as a `note`.

## An archive

```
archive/
  <CORRIDOR>/chain-0001/<CORRIDOR>.ndjson
  <CORRIDOR>/chain-0002/<CORRIDOR>.ndjson     only after missed records
  PROVENANCE/<CORRIDOR>.ndjson
  MANIFEST.json
```

Any other file is an error.

### Provenance

One JSON object per line, appended only. Unknown fields are an error.

A record:

| Field | Meaning |
|---|---|
| `v`, `kind`, `corridor` | `1`, `"record"`, the corridor |
| `seq`, `chain` | which record, in which chain directory |
| `archive_hash` | its hash in this archive |
| `core_hash` | its hash in the source when first seen |
| `identical_to_core` | whether the two are equal |
| `core_sha` | commit read; `null` if the source was not a commit |
| `core_ref` | ref read, or `"directory"` |
| `first_seen_at` | this machine's clock at ingest, not a commit time |
| `ingest_run` | CI run id; `null` outside CI |

A gap: `v`, `kind` `"gap"`, `corridor`, `from_seq`, `to_seq`, `detected_at`,
`reason`. Every missing `seq` below the newest must be covered by exactly one.

### Manifest

`schema` (1), `generated_by`, `core_pin`, and `files`: for each file its `path`
and `sha256`, and for chain files `records`, `first_seq`, `last_seq`,
`first_recorded_at`, `last_recorded_at`. It holds nothing that varies between
runs, so the same files always give the same bytes.

## Commands

```sh
wfdata ingest -archive archive -git PATH/TO/CORE-CLONE [-dry-run]
wfdata verify-archive [-previous EARLIER/archive] archive
```

Exit status for all commands: 0 success, 1 a check failed, 2 nothing could be
checked.

`verify-archive` alone cannot catch a chain that was shortened or rewritten with
provenance and manifest redone to match. `-previous` can: every earlier file must
still begin with the same bytes.
