# First contribution

Every command in sections 1 to 4, and `make lint`, was run on 2026-12-08 on a
fresh clone of commit `984cbdc`, starting from Go 1.22.2 on Linux. An earlier run
of sections 1 to 3 with empty Go caches took 154 seconds, downloads included.
Other systems have not been tried.

From a clean clone to a checked change. You need Git, Make and Go 1.22 or newer.
`go.mod` asks for Go 1.27.4, and Go fetches it on first use unless you have set
`GOTOOLCHAIN=local`.

## 1. Get it and run the tests

```sh
git clone https://github.com/Wayfare-labs/wayfare-data.git
cd wayfare-data
make build
make test
```

`make test` needs the network once, to download modules. The tests themselves do
not use it.

## 2. Verify a chain

```sh
make verify
```

Three lines starting `ok` follow, one per synthetic chain in
`testdata/core-window-synthetic`. Each gives the record count, the sequence range
and the head hash.

## 3. Break one and watch it fail

```sh
mkdir -p bin/try
sed '2s/"floor_loss_pct":"1.00"/"floor_loss_pct":"0.10"/' \
  testdata/core-window-synthetic/TEST-PRICED.ndjson > bin/try/TEST-PRICED.ndjson
./bin/wfdata verify bin/try
echo $?
```

You get a `FAIL` line saying record seq 2 was modified after it was written, then
`1`. `bin/` is ignored by Git.

Now try the limit:

```sh
head -n 5 testdata/core-window-synthetic/TEST-PRICED.ndjson > bin/try/TEST-PRICED.ndjson
./bin/wfdata verify bin/try
```

This passes with `records=5`. A chain shows that what is in it was not altered,
not that nothing was cut from the end.

## 4. Build an archive from the test chains

```sh
./bin/wfdata ingest -archive bin/archive -source testdata/core-window-synthetic
./bin/wfdata verify-archive bin/archive
./bin/wfdata ingest -archive bin/archive -source testdata/core-window-synthetic
```

The first run adds 30 records. The check lists three chains. The second run adds
0, because an ingest only adds what the archive does not have.

## 5. Make a change

1. Fork the repository and create a branch.
2. Write the test first and see it fail.
3. Make it pass, then run `make lint test`.
4. Open a pull request. CI must end with `ci-ok` green.

Keep one logical change per commit, with a subject that says what it does.

Never edit a file in `testdata/` by hand: each is listed with its hash in
`testdata/MANIFEST.json`. `make fixtures` regenerates them, and a diff there
needs a reason in the pull request.

Do not commit real Wayfare records. They contain third-party exchange rates that
may not be redistributed.

## Where things are

| Path | What | Who changes it |
|---|---|---|
| `cmd/wfdata` | the command | contributors |
| `internal/corecheck` | verification; the only code that imports the core | maintainer |
| `internal/archive` | the archive format and its checks | maintainer |
| `internal/ingest` | what gets added to an archive | maintainer |
| `testdata/` | synthetic chains and their manifest | maintainer |
| `.github/workflows/` | CI | maintainer |
| `docs/` | documentation | contributors, except `adr/` |

"Maintainer" means a mistake there could make a bad archive look good. Proposals
are welcome as issues.

Before changing anything that reads input or runs in CI, read the
[threat model](threat-model.md).

## What to work on

No issues are open yet. A proposed backlog is planned. Until then, open an issue
before writing anything larger than a documentation fix.
