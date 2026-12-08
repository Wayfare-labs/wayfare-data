package ingest_test

import (
	"context"
	"math/rand/v2"
	"os"
	"testing"

	"github.com/Wayfare-labs/wayfare-data/internal/archive"
	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

// For any history of appends, rotations and ingests, driven by the core's own
// store: the archive verifies, only ever grows, never differs from what the
// core measured, and has exactly the records an ingest saw.
func FuzzIngestAcrossRotations(f *testing.F) {
	for seed := range uint64(8) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, seed uint64) {
		rng := rand.New(rand.NewPCG(seed, 1))
		c, to := newCore(t), newArchive(t)
		window := 2 + rng.IntN(4)

		measured := map[int64]corecheck.Record{} // every record the core ever held
		seen := map[int64]bool{}                 // those present at some ingest
		held := func() []corecheck.Record {
			records, err := corecheck.ReadChain(context.Background(), corridor, read(t, c.file(corridor)))
			if err != nil {
				t.Fatal(err)
			}
			return records
		}
		previous := ""
		for step := range 8 {
			// Append one at a time, so that nothing is rotated away unnoticed
			// by this test's own bookkeeping.
			appends := rng.IntN(5)
			if step == 0 {
				appends++ // the core has at least one record from the start
			}
			for range appends {
				c.append(t, corridor, 1)
				all := held()
				measured[all[len(all)-1].Seq] = all[len(all)-1]
				c.rotate(t, window)
			}
			if rng.IntN(3) == 0 {
				continue // this ingest is missed
			}
			for _, r := range held() {
				seen[r.Seq] = true
			}
			mustRun(t, c.dir, to)
			if previous != "" {
				if err := archive.AppendOnly(previous, to); err != nil {
					t.Fatalf("seed %d step %d: %v", seed, step, err)
				}
			}
			previous = t.TempDir()
			if err := os.CopyFS(previous, os.DirFS(to)); err != nil {
				t.Fatal(err)
			}
		}
		if previous == "" {
			return // every ingest was missed
		}

		got := load(t, to, corridor).BySeq()
		if len(got) != len(seen) {
			t.Fatalf("seed %d: archived %d records, ingests saw %d", seed, len(got), len(seen))
		}
		for seq, r := range got {
			same, err := corecheck.SameContent(r, measured[seq])
			if err != nil || !same || !seen[seq] {
				t.Fatalf("seed %d: seq %d differs from what was measured (err %v)", seed, seq, err)
			}
		}
	})
}
