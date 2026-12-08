# ADR 0003: snapshots are kept outside Git history

Status: **proposed**. Nothing is built. It also waits on
[ADR 0005](0005-provider-rates.md): every snapshot holds a whole provider
response.

## Context

Measured at core `67f814f` ([retention](../retention.md)): snapshots are
58,873,009 bytes in 19,890 files, against 10,627,174 bytes of records. Projected
growth is 234 to 462 MB a year for snapshots and 41 to 82 MB for records.

## Proposal

Records go in Git. Snapshots are packed monthly into a compressed tar attached to
a GitHub release, with the SHA-256 of the tar and the list of snapshot hashes
that month's records name.

A record's `snapshot` hash remains evidence of what was seen even when the files
are not to hand; the core's `VerifySnapshots` allows them to be absent.

## Rejected

- **Snapshots in Git.** History only grows, and every clone would carry all of
  it.
- **Git LFS.** Storage and bandwidth cost money, and the files would depend on
  one host's service.

## What would be weaker

A release asset can be deleted or replaced by anyone with write access, unlike a
commit under a no-force-push rule. The checksum committed to Git detects
replacement, not loss.
