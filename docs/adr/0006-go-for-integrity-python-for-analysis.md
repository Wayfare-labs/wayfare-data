# ADR 0006: Go for chain integrity, Python for analysis

Status: **accepted** on 2026-12-25, implemented in `analysis/`.

## Context

Two different jobs live here. One hashes, seals and verifies records, and must give
the same answer as the core. The other counts records and computes statistics
over them, and never needs a hash.

## Decision

1. Whatever hashes, seals, verifies or writes a record is Go and goes through
   `internal/corecheck`, which calls the core's own code.
2. Whatever only reads records and computes numbers is Python, in `analysis/`,
   using the standard library alone at run time.
3. `analysis/` never imports `hashlib` and never writes a file. It prints JSON.
   `analysis/tests/test_boundary.py` fails if either changes.

## Why

- A second implementation of the hash could disagree with the core's, and then
  it is not clear which one is wrong.
- The statistics gain nothing from Go, and more people who might check them read
  Python.

## Cost

- Two toolchains in CI.
- The record's field names are written in both languages. The Python tests read
  the same sealed fixtures as the Go tests, so a renamed field fails there.
- `analysis/` trusts its input. It cannot tell a verified archive from an edited
  one, so its output is only worth something after `wfdata verify-archive` has
  passed on the same files.
