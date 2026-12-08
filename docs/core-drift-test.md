# Proposed core pull request: keep archived records readable

For the maintainer to open in
[Wayfare-labs/wayfare](https://github.com/Wayfare-labs/wayfare). It is the other
half of the [contract](contract-with-wayfare.md): the tests here notice a core
change only when the pin moves, while this one stops the change in the core's own
CI.

## Title

Test that records archived by wayfare-data still read and re-encode unchanged

## Description

> wayfare-data keeps a copy of the run store's records and compares them byte for
> byte. A change to the record's fields, their order or its encoding would break
> that, and the person making the change would not see it here.
>
> This adds a copy of wayfare-data's invented fixtures and a test that opens them
> with `runstore.Open` and re-encodes each record. One fixture fills every field
> the record has.
>
> `TestRecordHashIsPinned` already pins the hash of one record. This adds stored
> lines of record versions 1 to 6, and the fields that one leaves empty.
>
> No production code changes. No real data is added.
>
> - [ ] wayfare-data impact: none (this adds the check)

## Files

```sh
# from a clone of wayfare-data at the same level as the core
mkdir -p ../wayfare/runstore/testdata/wayfare-data
cp -r testdata/core-window-synthetic testdata/core-shape ../wayfare/runstore/testdata/wayfare-data/
```

`runstore/wayfare_data_test.go`:

```go
package runstore_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wayfare-labs/wayfare/runstore"
)

// Wayfare-labs/wayfare-data archives this store's records byte for byte.
// testdata/wayfare-data is a copy of its invented fixtures. If this fails, a
// change here would stop that archive verifying or matching: agree the change
// with it first, rather than regenerating the copy.
func TestWayfareDataFixturesStillRoundTrip(t *testing.T) {
	for _, dir := range []string{"core-window-synthetic", "core-shape"} {
		dir = filepath.Join("testdata", "wayfare-data", dir)
		store, err := runstore.Open(dir) // verifies every chain
		if err != nil {
			t.Fatal(err)
		}
		corridors, err := store.Corridors(context.Background())
		if err != nil || len(corridors) == 0 {
			t.Fatalf("%s: no chains read: %v", dir, err)
		}
		for _, c := range corridors {
			records, err := store.All(context.Background(), c)
			if err != nil {
				t.Fatal(err)
			}
			var again bytes.Buffer
			for _, r := range records {
				line, err := json.Marshal(r)
				if err != nil {
					t.Fatal(err)
				}
				again.Write(append(line, '\n'))
			}
			want, err := os.ReadFile(filepath.Join(dir, c+runstore.FileExt))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(again.Bytes(), want) {
				t.Errorf("%s: records no longer encode to the same bytes", c)
			}
		}
	}
}
```

## What was checked

On 2026-12-08, in a copy of core `5c6f4fe` with these files added:

| Check | Result |
|---|---|
| `go test ./runstore/` | passed |
| `go test .` in a git repository | passed |
| `FloorLossPct` and `FloorSize` swapped in `runstore.Record` | the new test failed |

The rest of the core's packages were not run with the change.
