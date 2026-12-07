# Format

## What exists: a directory of chain files

`wfdata verify DIR` reads every `*.ndjson` file directly in `DIR`.

A chain file is named `<CORRIDOR>.ndjson`, in upper case, and holds one record per
line as the core writes it ([the core's run store](https://github.com/Wayfare-labs/wayfare/blob/5c6f4fe626cc4c59008d40cb497b0183f27a62a0/docs/run-store.md)).
It passes only if:

1. it is a regular file with at least one record;
2. each line is byte for byte what the core's encoder produces for that record,
   with a record version from 1 to 6;
3. each record's `corridor` matches the file name;
4. `seq` rises by exactly one from line to line;
5. the core's reader accepts every hash and link, starting from the genesis hash.

A missing newline after the last line is accepted. A record stamped earlier than
the one before it is reported as a `note`.

Exit status: 0 all passed, 1 something failed, 2 nothing could be checked.

## Planned: the archive layout

Not built. Written here so the verifier's one-directory scope makes sense.

```
archive/
  <CORRIDOR>/chain-0001/<CORRIDOR>.ndjson
  PROVENANCE/<CORRIDOR>.ndjson
  MANIFEST.json
```

A second chain directory would start only if records were missed and cannot be
recovered.
