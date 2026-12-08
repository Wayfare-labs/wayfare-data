# 2026-12-08, second sitting: the contract with the core

Same day as the M2 sitting. This is work the earlier milestones left undone, taken
up while M3 waits on the licence question.

## Done

| Commit | Subject |
|---|---|
| `eef13f4` | Pin the encoding of a record with every field filled |
| `e3afc10` | Fail when the core's constants, workflow or command change |
| `d8f45d4` | Fix a version test that could pass without altering anything |
| `5e23138` | Add make drift to test against another core version |
| `23d63ff` | Document the contract with the core and the core's half of it |
| `cdf3d3c` | Record that nothing watches the core for drift on a schedule |

CI run `48043217820` (commit `cdf3d3c`): every job and `ci-ok` passed, including
`offline-tests`, which builds the pinned core's command with no network.

## Checks of the checks

| Run | Result |
|---|---|
| `make drift REF=main` (the pinned commit) | passed, as it must |
| `scripts/drift.sh ef55fd06c520e800fc62cc76ed60bcfdadf00383` (2026-11-18, record version 4) | failed: two packages did not compile, and version 5 fixtures were refused |
| The proposed core test, with two core fields swapped | failed |

## What surprised me

- The fixtures left most record fields empty, so a change to a nested field would
  have passed every test here. M1 described them as drift protection without that
  caveat.
- Scenario 11 replaced a hard-coded `"version":6`. On a core writing another
  version it changed nothing and tested nothing. The run against the older core
  showed it.
- `scripts/drift.sh 05b446626f6f169b927b18822bd08c700f4f80de` cannot run: Go
  refuses to fetch that core commit because two file names differ only in case.

## Not verified

- The core's other packages with the proposed test added; only `runstore` and the
  top level were run.
- The first-contribution guide was not re-run. Its commands did not change.

## Not done

- The core pull request itself ([text](../core-drift-test.md)): the maintainer's.
- No scheduled drift run.

## Threat model

T-S2 now cites the full-record fixture and the command test. Added T-S4: the core
changes after the pin and nobody notices; open. 33 threats: 10 mitigated, 9
partially mitigated, 8 open, 6 accepted.

## Next

M3 still waits on [ADR 0005](../adr/0005-provider-rates.md). Without publishing
any rate: the analysis package from M4 against invented archives, or a weekly
drift workflow.
