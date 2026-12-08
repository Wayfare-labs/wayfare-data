# Threat model

Draft. Statuses are the maintainer's to change.

Last verified against commit `7c81bb2` on 2026-12-08; rows T-S2 and T-S4
against `5e23138` the same day.

## 1. Scope and what is protected

This repository will hold a copy of Wayfare's measurement records. Today it holds
a verifier, an ingest and invented test chains. Nothing runs the ingest on a
schedule and no archive is published. In order of importance:

1. **Integrity and provenance of archived records.** Failure means a figure
   nobody measured, or a measured one silently removed, is cited as history.
2. **The claim that a copy is untampered.** A verifier that passes bad data is
   worse than none, because people stop looking.
3. **CI and bot credentials.** Failure lets someone else write the archive.
4. **The right to publish what is held.** Failure breaks a provider's terms.
5. **Readers' trust in what a pass means.**

## 2. Actors

| Actor | Can |
|---|---|
| Anonymous reader | clone, run the verifier, quote results |
| Contributor | open pull requests from a fork, including changes to code, tests and workflows |
| Holder of a maintainer account or bot token | push to branches, change settings |
| Writer to the core repository | rewrite `automation/measure` and everything on it |
| Rate provider, Horizon, anchors | decide what the core observes |
| Whoever supplies a directory to verify | choose its names, bytes and file types |
| Consumer who misreads output | treat a pass as a guarantee, or a record as a price |

## 3. Data flow and trust

```
 provider, Horizon, anchors        ASSUMED HONEST by the archive
            |
            v
 core measure workflow --> automation/measure (force-pushed)
            |                 ASSUMED: what is there is what was measured
            v
 wfdata ingest (run by hand) --> archive/ [none published] --> readers
                             |
 any directory of chains --> wfdata verify --> ok / FAIL / unknown
                             |
                 TRUSTED: pinned core module (go.sum), Go toolchain
```

Nothing upstream of `automation/measure` can be checked from the records. The
verifier and the ingest treat what they are given as hostile. The ingest assumes
the clone it runs `git` in was made by the operator.

## 4. Threats

Impact and likelihood are judgements, each with its reason. File references are
to `internal/corecheck/corecheck.go` unless another file is named. Tests are in
`internal/corecheck` unless another place is named.

| ID | Threat | Actor | Asset | Impact | Likelihood | Mitigation | Evidence | Status |
|---|---|---|---|---|---|---|---|---|
| T-D1 | A record is altered and every later hash recomputed | contributor, token holder | 1 | High: passes verification on its own | Low today: no archive. Easy to do: the hash rule is public | comparison with an earlier copy (`internal/archive/manifest.go`, `AppendOnly`); no job runs it yet | `TestRewrittenProvenanceIsCaughtAgainstAnEarlierCopy` (`internal/archive`) | partially-mitigated |
| T-D2 | Records cut from the end of a chain | anyone with a copy | 1, 2 | High: removes inconvenient results | Medium: trivial to do | provenance must match record for record; consistent forgery is caught only by `AppendOnly`, which no job runs yet | `TestShortenedArchiveIsCaughtOnlyAgainstAnEarlierCopy`; `TestTruncationIsNotDetected` shows a lone chain still passes | partially-mitigated |
| T-D3 | The source branch is rewritten or deleted before records are copied | writer to the core, or a faulty workflow run | 1 | High: no other copy of most records | Medium: force-pushed every sweep | manual backup tag ([human-steps](human-steps.md)) | none | open |
| T-D4 | A bot token or CI run writes false records | token holder | 1, 3 | High: false history appended | Low: no bot or secret exists | no workflow has write permission or uses a secret | `TestWorkflowsArePinnedAndUnprivileged` (root) | open: a scheduled ingest will need write access |
| T-D5 | A faithfully recorded measurement is wrong: manipulated book, bad mid, false quote | provider, trader, anchor | 5 | Medium: misleading history | Medium: thin markets are what is measured | none possible here; records keep the two mids and their divergence | none | accepted: the archive records observations, not truth |
| T-D6 | Missing records are invisible and bias a trend | nobody needed | 5 | Medium | High: observed about 2 records a day against 4 scheduled | a missing `seq` must be declared as a gap; sweeps that never produced a record leave no `seq` behind | `TestBrokenArchivesAreRejected/undeclared_gap` | partially-mitigated: no time-based gap report |
| T-D7 | Core rotation changes every hash, or drops records before they are copied | core workflow | 1 | High | Certain if unaddressed; dates in [ADR 0002](adr/0002-record-identity-and-rotation.md) | re-seal onto the archive's chain and declare gaps (`internal/ingest/ingest.go`); nothing runs the ingest | `TestIngestAfterCoreRotationResealsInArchiveTerms`, `FuzzIngestAcrossRotations` | partially-mitigated |
| T-D8 | A released snapshot archive is replaced | token holder | 1 | Medium | Low: no releases exist | none | none | open |
| T-D9 | Publishing rates breaks the provider's terms | maintainer, contributor | 4 | High: takedown or claim | High if records were archived unchanged | no real records committed | `TestNoRealRecordsCommitted` (root) catches files naming a provider; it would miss a bare rate | open ([ADR 0005](adr/0005-provider-rates.md)); the core already publishes them |
| T-D10 | The archive is used as a price feed or settlement input | consumer | 5 | High for that consumer | Low | README says it is not one | none possible | accepted |
| T-D11 | Oversized or numerous inputs exhaust memory or disk | supplier of a directory, contributor | 2 | Low: a failed run | Low | line limit in the verifier; 64 MiB per source file in the ingest; no limit on file count, or on file size in `wfdata verify` | `TestTamperedChainsAreRejected/huge_run_of_whitespace`, `TestOversizedSourceFileIsRefusedUnread` | partially-mitigated |
| T-D12 | Wrong recording clock distorts time series | core host | 5 | Medium | Low: hosted runners | out-of-order stamps reported (`:151`); future or drifting stamps not detected | `TestEarlierTimestampIsReported` | partially-mitigated |
| T-V1 | Content outside the hash: added field, repeated key, changed line endings | supplier | 1, 2 | High: other parsers read what was never hashed | Low | line must equal the core's encoding (`:137`), split on `\n` only (`:112`) | `TestTamperedChainsAreRejected/field_added`, `key_repeated_with_another_value`, `CRLF_line_endings` | mitigated |
| T-V2 | A chain file is skipped, so its contents are never checked | supplier | 2 | High: pass without a check | Low | exact name required (`:77`), regular files only (`:79`) | `TestMisplacedChainFilesAreRejected`, `TestSymlinkedChainIsRejected` | mitigated |
| T-V3 | Checking nothing is reported as success | supplier, operator error | 2 | High | Medium: a wrong path is a common mistake | `ErrNothingToVerify`, exit 2 (`:63`, `:89`) | `TestNothingToVerifyIsNotAPass`, `TestExitCodes` (`cmd/wfdata`) | mitigated |
| T-V4 | Edit, deletion, repetition or reordering without recomputing hashes | anyone | 1 | High | Medium | contiguous `seq` (`:147`); hashes and links by the core (`:93`) | `TestTamperedChainsAreRejected` | mitigated |
| T-V5 | A chain is presented as another corridor's | supplier | 1 | High | Low | record corridor must match file name (`:140`) | `TestMisplacedChainFilesAreRejected/another_corridor` | mitigated |
| T-V6 | Crafted bytes crash the verifier | supplier | 2 | Low | Low | standard decoder | `FuzzInspect`, 30 s in CI | partially-mitigated: fuzzing shows no absence |
| T-V7 | Stray or nested files in an archive go unchecked | contributor | 2 | Medium | Medium | `verify-archive` refuses any file outside the layout; `wfdata verify` still reads one directory only | `TestBrokenArchivesAreRejected/stray_file_in_a_subdirectory` | mitigated |
| T-V8 | A file changes between the line checks and the core's read | local process | 2 | Medium | Very low: needs write access during a run | none | none | accepted: such an attacker can also replace the verifier |
| T-I1 | The source changes a record already archived | writer to the core | 1 | High | Low, but seen once between `main` and the branch | the run stops and writes nothing | `TestIngestStopsOnContentMismatchSameSeq` (`internal/ingest`) | mitigated |
| T-I2 | The source adds invented records, or presents a forged window above the archive's newest | writer to the core | 1 | High: archived as real | Low | none: a well-formed new record cannot be told from a measured one; provenance names the commit it came from | `TestIngestSurvivesBranchRewrittenWithSameRecords` checks the commit is recorded | accepted |
| T-I3 | Hostile source: odd file names, symlinks, a ref that looks like a flag | writer to the core | 1, 3 | High: write outside the archive | Low | names limited to two asset codes; regular files only; `--end-of-options` | `TestReadChainRefusesUnsafeCorridorNames` (`internal/corecheck`), `TestSourceFilesAreRefusedNotSkipped`, `TestGitSourceRefusals` | mitigated |
| T-I4 | One conflicting corridor stops preservation of all of them | writer to the core, or a fork like NGNT's | 1 | High if unnoticed | Medium | chosen behaviour; the [runbook](wrong-published-figure.md) says to treat it as urgent; no alert exists | none | open |
| T-I5 | An interrupted ingest leaves a half-written archive | crash, full disk | 1 | Medium | Low | built and checked in a staging copy, then swapped in; a damaged archive is not built on | `TestIngestRefusesToBuildOnADamagedArchive`; no test interrupts the swap | partially-mitigated |
| T-I6 | The clone given to `-git` carries configuration that runs programs | supplier of a clone | 3 | High | Very low: only plumbing commands are used, on a clone the operator made | none beyond the choice of commands | none | accepted |
| T-S1 | A pinned module or action is replaced upstream | upstream account holder | 2, 3 | High | Low | `go.sum`; actions pinned by commit | `go mod verify` (job `build-and-test`), `TestWorkflowsArePinnedAndUnprivileged` | mitigated |
| T-S2 | The pinned core commit itself verifies wrongly or is malicious | writer to the core | 2 | High | Low: same maintainer | pinned by commit; fixtures, one with every field filled, must rebuild to identical bytes; the core's command must still reject an altered chain | `TestPinnedCoreStillWritesTheSameBytes`, `TestDriftCoreCommand` (root) | partially-mitigated: detects encoding changes and one tamper case, not every weaker check |
| T-S3 | `govulncheck` is fetched at run time and runs repository code in CI | upstream | 3 | Low: job is read-only | Low | exact version, checked by the Go checksum database | none | accepted |
| T-S4 | The core changes after the pin and nobody notices until records stop being accepted | core maintainer, by accident | 1 | High: preservation stops | Medium: the core changes often | `make drift` (`scripts/drift.sh`) shows it when run by hand; the ingest refuses what it does not understand | `TestIngestRejectsUnknownRecordVersion9` (`internal/ingest`) for the refusal; nothing schedules the drift run | open |
| T-C1 | A pull request weakens a test or workflow and merges | malicious contributor | 2, 3 | High | Medium without review rules | none yet: no `CODEOWNERS`, no ruleset; the policy tests can be edited in the same pull request | none | open |
| T-C2 | A fork's pull request reads secrets or writes the repository | malicious contributor | 3 | High | Low | `pull_request` only, `contents: read`, no secrets | `TestWorkflowsArePinnedAndUnprivileged` | mitigated |
| T-R1 | History on `main` is rewritten, so a published record can be disowned | token or maintainer account holder | 1 | High | Low | none: no branch ruleset | none | open |

## 5. Abuse cases as tests

Each `mitigated` and `partially-mitigated` row names its test above. Run them with
`make test`; the three fuzz targets run in the `fuzz` job of CI.

## 6. Out of scope

- Whether a measurement was correct. That belongs to the core.
- Availability: files in Git, no service.
- Compromise of GitHub itself or of the reader's machine.
- Automatic merging: none exists here. Adding it requires a review of this model.
- Personal data: records describe markets, not people.

Considered and rejected: signing each record here. The signature would only say
this repository saw the record, which Git history already says.

## 7. Assumptions

| Assumption | If it fails |
|---|---|
| The pinned core commit is the code that was reviewed | T-S1, T-S2 |
| `automation/measure` holds what the sweeps wrote | T-D1, T-D3 |
| The maintainer's account is not compromised | T-R1, T-D4 |
| SHA-256 resists forged collisions | no row: not defended |

## 8. Residual risk

A pass means each file is internally consistent, encoded as the core encodes it,
and, for an archive, accounted for by its provenance. Without an earlier copy to
compare, a reader must not infer that nothing was removed or recomputed. In any
case they must not infer that no sweep was missed or that any figure is right.

## 9. Misuse and over-trust

The README says: "A chain that verifies shows the records are consistent with each
other, not that any measurement was right." and "Not a price feed or a settlement
input."

## 10. Disclosure and response

Vulnerabilities: see [SECURITY.md](../SECURITY.md). A wrong published record:
see the [runbook](wrong-published-figure.md).

## 11. When to review

A new dependency, workflow, network call, input or output format; any change to
`internal/corecheck`; a new core pin; the first ingest; a change in a provider's
terms.
