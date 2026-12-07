# ADR 0005: publishing third-party reference rates

Status: **proposed**. The open question is the maintainer's to settle.

## Context

Records and snapshots carry rates from ExchangeRate-API, whose terms forbid
redistribution. Quotes and counts are in [../licensing.md](../licensing.md). An
archive of unchanged records would redistribute them.

On 2026-12-07 the maintainer chose to commit no real rates for now.

## Decision so far

No real records or snapshots are committed. Tests use invented chains.

## The question

May this repository publish records unchanged? Possible answers:

| Answer | Consequence |
|---|---|
| The provider gives written permission | Archive records unchanged, with the attribution it asks for. |
| No permission; change what is published | Publish only hashes, counts and timestamps. Records cannot be verified by a stranger without a copy from elsewhere, which removes most of the point. |
| No permission; change the source | The core scores against a provider whose terms allow publication. Old records stay unpublishable here. |

Removing the rate from a record is not an option: it changes the bytes, so the
record's hash no longer matches.

## What waits on this

The first ingest, the evidence document and the snapshot tarballs.
