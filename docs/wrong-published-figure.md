# When something published here is wrong

Nothing is published yet. This is the procedure for when it is.

**Never edit, remove or re-seal an archived record.** The archive's value is that
it does not change. A wrong record stays, and is marked.

## First, which kind of wrong

| Kind | Example | What to do |
|---|---|---|
| The measurement is wrong | a bad reference mid, a manipulated book | below |
| The archive differs from what the core wrote | a copy was altered | treat as a security incident ([SECURITY.md](../SECURITY.md)) |
| A derived figure is wrong | a miscounted gap | fix the code, regenerate, say so in the changelog |

## A wrong measurement

1. Open an issue naming the corridor and `seq`, what is wrong and how you know.
2. If the core appends a correction record (record version 5 and later can carry
   one), the next ingest archives it like any other record.
3. Add `docs/corrections/<date>-<corridor>-<seq>.md`: what was published, why it
   is wrong, how to check, and when it was noticed. Say "unknown" where it is.
4. When derived series exist, they must flag the `seq`, not drop it.

## When ingest stops on a disagreement

`wfdata ingest` exits 1 with `source disagrees with the archive`, and writes
nothing for any corridor.

1. Do not delete the archive or the source to get past it.
2. Save both: tag the core commit that was read.
3. Compare the named record in both.
4. If the core's history was rewritten, record that in `docs/corrections/` and
   decide there how to continue. The ingest has no override.

While it is stopped, **no corridor is being preserved**. Treat it as urgent.

## When the archive does not verify

Restore `archive/` from the last commit that does, and compare every later commit
against it:

```sh
wfdata verify-archive -previous PATH/TO/GOOD/archive archive
```
