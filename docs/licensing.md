# Licensing

Code in this repository is Apache-2.0. **No licence is offered for any
measurement data, and none is published here.**

This page records what the providers say. It is not legal advice.

## ExchangeRate-API

The core calls the keyless endpoint `https://open.er-api.com/v6/latest/`
(`refrate/exchangerate.go` at `5c6f4fe`). Read on 2026-12-07:

From <https://www.exchangerate-api.com/docs/free>:

- "This open access API is subject to our Terms and requires attribution."
- "You are, however, not allowed to re-distribute it."

From <https://www.exchangerate-api.com/terms>:

- "this license does not permit re-distribution of our data."
- "data gathered from our API cannot be re-distributed - caching is for customer
  end-use only."

The core's `docs/reference-providers.md` (entry dated 2026-10-21) says
attribution is not stated as required on the free-plan homepage. That page
describes the keyed product, not the endpoint the core calls.

## Where the provider's data is

| What | Contains |
|---|---|
| Each record | the provider's mid rate for the corridor's currency, as `reference.mid` or `reference.secondary_mid` |
| Each snapshot directory | the provider's whole response |

Counted on 2026-12-07 at `automation/measure` `67f814f`: all 931 snapshot
directories hold a whole response; the one opened lists 166 rates.

```sh
cd data/snapshots
for d in *; do
  grep -q '"provider":"https://www.exchangerate-api.com"' $d/responses/*.json && echo $d
done | wc -l
```

Both are already public in the core repository. A search of core `main` for the
provider's attribution text, "Rates By Exchange Rate API", found nothing.

## Other providers

According to the core's `docs/reference-providers.md`, `currency-api` is CC0 and
`floatrates` links no terms page. Neither was re-read.

## What this repository does until the maintainer decides

- Commits no real record, snapshot or rate. Test chains are invented.
- May publish counts, timestamps and record hashes, which carry no rate.
- Builds no ingest workflow that would publish records.

## A request the maintainer can send

To `support@exchangerate-api.com`, the address on the terms page:

> Subject: Permission to publish rates from the open access API in a public archive
>
> We run an open-source project that measures payment corridors. Every six hours
> it requests your open access API and stores two things in a public Git
> repository: the one mid rate it compared against, and the full response as
> evidence of what it saw.
>
> We would like to keep publishing this history so that others can check our
> figures. It is not offered as a rate feed or API.
>
> 1. May we publish the individual mid rates, with attribution?
> 2. May we publish the full stored responses, with attribution?
> 3. If neither, is there a plan or written permission under which we could?
