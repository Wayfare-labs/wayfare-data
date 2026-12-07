# Security

## Supported versions

There are no releases. Only the current `main` receives fixes.

## Reporting a vulnerability

A private reporting channel **has not been chosen yet**. Until it is, open an
issue that says you have a security report and gives no detail, and wait for the
maintainer to arrange a private way to receive it.

One person maintains this repository. No response time is promised.

## What counts

- `wfdata verify` reporting `ok` for data that was altered in a way the
  [threat model](docs/threat-model.md) lists as mitigated.
- A way for a pull request to gain write access or reach a secret.
- A crash or runaway resource use from a crafted input.

## What does not

- A verified chain that lost records from its end, or was recomputed in full.
  Both are known and listed as open.
- A measurement you believe is wrong. Report it to
  [the core](https://github.com/Wayfare-labs/wayfare).
