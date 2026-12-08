# Findings for the core maintainer

Things seen while building the archive. Each is an observation with how to check
it, not a diagnosis. Core `main` is `5c6f4fe` throughout.

## 1. `main` and `automation/measure` hold different NGNT records at seq 1

| Where | `recorded_at` | `hash` begins |
|---|---|---|
| `main` (added by `05b4466`) | 2026-10-17T23:36:46Z | `sha256:6f00182951a8` |
| `automation/measure` `bc76f49` | 2026-10-18T19:48:10Z | `sha256:39bf526ed1d6` |

```sh
git show 5c6f4fe:data/USDC-NGNT.ndjson | head -n1 | jq '.seq, .recorded_at, .hash'
git show bc76f49:data/USDC-NGNT.ndjson | head -n1 | jq '.seq, .recorded_at, .hash'
```

NGNC, GHSC and KESC have identical first records on both. `measure.yml` says the
branch holds every record `main` has; for NGNT it does not. Why is unknown.

## 2. USDC-NGNT has no record after 2026-10-20

It is registered with an NGN peg, so the registry-derived sweep would be expected
to include it. Why is unknown.

## 3. About two records a day, not four

2.03 per corridor per day over the 14 days to 2026-12-06, against a six-hour
schedule ([retention](retention.md)). The records do not show whether sweeps were
not started or failed.

## 4. Rotated records are not kept by git history

See [ADR 0001](adr/0001-delivery-is-a-pull.md), Context. This matters from the
date in [ADR 0002](adr/0002-record-identity-and-rotation.md).

## 5. `wayfared -verify-store` succeeds when it checked nothing

It exits 0 for a missing directory (which it creates), for an empty one, and for
a chain file whose name is in lower case, even with an altered record inside.

## 6. Rate provider terms

See [licensing](licensing.md).
