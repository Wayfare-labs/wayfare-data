package ingest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wayfare-labs/wayfare/runstore"

	"github.com/Wayfare-labs/wayfare-data/internal/archive"
	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
	"github.com/Wayfare-labs/wayfare-data/internal/ingest"
)

const (
	corridor = "TEST-FIXTURE"
	fixtures = "../../testdata/core-window-synthetic"
)

var seenAt = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

// core is a stand-in for the core's data directory, driven by its own store.
type core struct {
	dir  string
	next int
}

func newCore(t *testing.T) *core {
	t.Helper()
	return &core{dir: t.TempDir()}
}

func (c *core) append(t *testing.T, name string, n int) {
	t.Helper()
	store, err := runstore.Open(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	for range n {
		c.next++
		err := store.Append(context.Background(), &runstore.Record{
			Corridor:     name,
			RecordedAt:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(c.next) * time.Hour),
			FloorLossPct: "1.00",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func (c *core) rotate(t *testing.T, window int) {
	t.Helper()
	store, err := runstore.Open(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Rotate(context.Background(), window); err != nil {
		t.Fatal(err)
	}
}

func (c *core) file(name string) string { return filepath.Join(c.dir, name+".ndjson") }

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func run(t *testing.T, from, to string) (ingest.Result, error) {
	t.Helper()
	src, err := ingest.FromDir(from)
	if err != nil {
		return ingest.Result{}, err
	}
	return ingest.Run(context.Background(), src, ingest.Options{Archive: to, Now: seenAt})
}

func mustRun(t *testing.T, from, to string) ingest.Result {
	t.Helper()
	res, err := run(t, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added() > 0 {
		if _, err := archive.Verify(context.Background(), to); err != nil {
			t.Fatalf("ingest left an archive that does not verify: %v", err)
		}
	}
	return res
}

// tree is every file under root, for before-and-after comparison.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		out[strings.TrimPrefix(path, root)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func newArchive(t *testing.T) string { return filepath.Join(t.TempDir(), "archive") }

func load(t *testing.T, root, name string) *archive.Corridor {
	t.Helper()
	all, err := archive.Load(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return all[name]
}

// Scenario 1, on invented chains: real records are not committed.
func TestIngestEmptyArchiveFromCoreWindow(t *testing.T) {
	to := newArchive(t)
	res := mustRun(t, fixtures, to)
	if res.Added() != 30 || len(res.Changes) != 3 {
		t.Fatalf("added %d in %d corridors", res.Added(), len(res.Changes))
	}
	for _, name := range []string{"TEST-DERIVATIVE", "TEST-NOMARKET", "TEST-PRICED"} {
		got := read(t, filepath.Join(to, archive.ChainPath(name, "chain-0001")))
		if !bytes.Equal(got, read(t, filepath.Join(fixtures, name+".ndjson"))) {
			t.Errorf("%s: not copied byte for byte", name)
		}
		for _, e := range load(t, to, name).Entries {
			if !e.IdenticalToCore || e.FirstSeenAt != "2026-06-01T12:00:00Z" || e.CoreSHA != nil || e.IngestRun != nil {
				t.Fatalf("%s: provenance %+v", name, e)
			}
		}
	}
}

// Scenario 2.
func TestIngestIsIdempotent(t *testing.T) {
	to := newArchive(t)
	mustRun(t, fixtures, to)
	before := tree(t, to)
	res := mustRun(t, fixtures, to)
	if res.Added() != 0 || !maps.Equal(before, tree(t, to)) {
		t.Fatalf("second run added %d or changed files", res.Added())
	}
}

// Scenario 3.
func TestIngestAppendsOnlyNewSeq(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 3)
	mustRun(t, c.dir, to)
	before := tree(t, to)
	c.append(t, corridor, 2)
	res := mustRun(t, c.dir, to)
	if res.Added() != 2 || res.Changes[0].FromSeq != 4 || res.Changes[0].ToSeq != 5 || res.Changes[0].Resealed != 0 {
		t.Fatalf("%+v", res.Changes)
	}
	after := tree(t, to)
	for path, data := range before {
		if path != "/MANIFEST.json" && !strings.HasPrefix(after[path], data) {
			t.Errorf("%s was rewritten", path)
		}
	}
	if !bytes.Equal(read(t, filepath.Join(to, archive.ChainPath(corridor, "chain-0001"))), read(t, c.file(corridor))) {
		t.Fatal("archive and core differ before any rotation")
	}
}

// resealed rewrites a record's figure and recomputes every hash after it, so
// that the chain verifies again.
func resealed(t *testing.T, data []byte, seq int, old, new string) []byte {
	t.Helper()
	lines := bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	prev := corecheck.Genesis
	var out bytes.Buffer
	for i, line := range lines {
		if i+1 == seq {
			edited := bytes.Replace(line, []byte(old), []byte(new), 1)
			if bytes.Equal(edited, line) {
				t.Fatalf("%q not found", old)
			}
			line = edited
		}
		var r runstore.Record
		if err := json.Unmarshal(line, &r); err != nil {
			t.Fatal(err)
		}
		r.PrevHash = prev
		if err := r.Seal(); err != nil {
			t.Fatal(err)
		}
		sealed, err := json.Marshal(&r)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(sealed, '\n'))
		prev = r.Hash
	}
	return out.Bytes()
}

// Scenario 4.
func TestIngestStopsOnContentMismatchSameSeq(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 3)
	c.append(t, "TEST-OTHER", 1)
	mustRun(t, c.dir, to)
	before := tree(t, to)

	forged := resealed(t, read(t, c.file(corridor)), 2, `"floor_loss_pct":"1.00"`, `"floor_loss_pct":"0.00"`)
	if err := os.WriteFile(c.file(corridor), forged, 0o644); err != nil {
		t.Fatal(err)
	}
	c.append(t, corridor, 1)
	c.append(t, "TEST-OTHER", 1) // a good corridor must not be written either

	_, err := run(t, c.dir, to)
	if !errors.Is(err, ingest.ErrConflict) || !strings.Contains(err.Error(), "seq 2") {
		t.Fatalf("got %v", err)
	}
	if !maps.Equal(before, tree(t, to)) {
		t.Fatal("archive changed")
	}
}

// Scenario 5.
func TestIngestRejectsSourceThatFailsCoreVerify(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 3)
	data := bytes.Replace(read(t, c.file(corridor)), []byte(`"1.00"`), []byte(`"0.00"`), 1)
	if err := os.WriteFile(c.file(corridor), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, c.dir, to); err == nil || !strings.Contains(err.Error(), "does not verify") {
		t.Fatalf("got %v", err)
	}
	if len(tree(t, to)) != 0 {
		t.Fatal("something was written")
	}
}

// Scenario 6.
func TestIngestAfterCoreRotationResealsInArchiveTerms(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 5)
	mustRun(t, c.dir, to)
	c.append(t, corridor, 2)
	c.rotate(t, 5) // the core now holds seq 3 to 7, every hash changed

	res := mustRun(t, c.dir, to)
	if res.Added() != 2 || res.Changes[0].Resealed != 2 || res.Changes[0].Gap != nil {
		t.Fatalf("%+v", res.Changes)
	}
	got := load(t, to, corridor)
	if len(got.Chains) != 1 || len(got.Chains[0].Records) != 7 {
		t.Fatalf("want one chain of 7, got %d chains", len(got.Chains))
	}
	for i, e := range got.Entries {
		if e.IdenticalToCore != (i < 5) {
			t.Errorf("seq %d: identical_to_core=%v", e.Seq, e.IdenticalToCore)
		}
	}
	// And a further run against the rotated window adds nothing.
	if again := mustRun(t, c.dir, to); again.Added() != 0 {
		t.Fatalf("added %d on a repeat", again.Added())
	}
}

// Scenario 7.
func TestIngestRecordsGapWhenWindowBeginsAboveTip(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 3)
	mustRun(t, c.dir, to)
	c.append(t, corridor, 7)
	c.rotate(t, 4) // seq 7 to 10 remain; 4, 5 and 6 were never seen

	res := mustRun(t, c.dir, to)
	gap := res.Changes[0].Gap
	if gap == nil || gap.FromSeq != 4 || gap.ToSeq != 6 || res.Changes[0].Chain != "chain-0002" {
		t.Fatalf("%+v", res.Changes[0])
	}
	got := load(t, to, corridor)
	if n := len(got.BySeq()); n != 7 {
		t.Fatalf("%d records; the missing three must not be invented", n)
	}
}

func TestIngestRecordsGapWhenCoreRotatedBeforeFirstIngest(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 6)
	c.rotate(t, 4)
	res := mustRun(t, c.dir, to)
	gap := res.Changes[0].Gap
	if gap == nil || gap.FromSeq != 1 || gap.ToSeq != 2 || res.Changes[0].Chain != "chain-0001" {
		t.Fatalf("%+v", res.Changes[0])
	}
}

// Scenario 10.
func TestIngestHandlesMixedVersions(t *testing.T) {
	to := newArchive(t)
	mustRun(t, fixtures, to)
	data := read(t, filepath.Join(to, archive.ChainPath("TEST-PRICED", "chain-0001")))
	for _, v := range []string{`{"version":1,`, `{"version":3,`, `{"version":4,`, `{"version":5,`, `{"version":6,`} {
		if !bytes.Contains(data, []byte(v)) {
			t.Errorf("no record starting %s", v)
		}
	}
}

// Scenario 11.
func TestIngestRejectsUnknownRecordVersion9(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 1)
	written := read(t, c.file(corridor))
	data := bytes.Replace(written, fmt.Appendf(nil, `{"version":%d,`, runstore.Version), []byte(`{"version":9,`), 1)
	if bytes.Equal(data, written) {
		t.Fatal("the version was not altered")
	}
	if err := os.WriteFile(c.file(corridor), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, c.dir, to); err == nil || !strings.Contains(err.Error(), "record version 9") {
		t.Fatalf("got %v", err)
	}
}

// Scenario 12.
func TestIngestNewCorridorAppears(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 2)
	mustRun(t, c.dir, to)
	c.append(t, "TEST-NEW", 1)
	if res := mustRun(t, c.dir, to); res.Added() != 1 || res.Changes[0].Corridor != "TEST-NEW" {
		t.Fatalf("%+v", res.Changes)
	}
}

func TestIngestCorridorDisappearsIsNotDeletion(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 2)
	c.append(t, "TEST-OTHER", 2)
	mustRun(t, c.dir, to)
	before := tree(t, to)
	if err := os.Remove(c.file("TEST-OTHER")); err != nil {
		t.Fatal(err)
	}
	res := mustRun(t, c.dir, to)
	if !maps.Equal(before, tree(t, to)) || len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "TEST-OTHER") {
		t.Fatalf("notes %v", res.Notes)
	}
}

// Scenario 13. The core accepts a last line with no newline; the archive adds it.
func TestIngestToleratesMissingTrailingNewline(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 2)
	full := read(t, c.file(corridor))
	if err := os.WriteFile(c.file(corridor), bytes.TrimSuffix(full, []byte("\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, c.dir, to)
	if !bytes.Equal(read(t, filepath.Join(to, archive.ChainPath(corridor, "chain-0001"))), full) {
		t.Fatal("archived bytes differ")
	}
}

func TestSourceBehindArchiveAddsNothingAndSaysSo(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 3)
	mustRun(t, c.dir, to)
	lines := bytes.SplitAfter(read(t, c.file(corridor)), []byte("\n"))
	if err := os.WriteFile(c.file(corridor), lines[0], 0o644); err != nil {
		t.Fatal(err)
	}
	res := mustRun(t, c.dir, to)
	if res.Added() != 0 || len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "behind the archive") {
		t.Fatalf("%+v", res)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	to := newArchive(t)
	src, err := ingest.FromDir(fixtures)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ingest.Run(context.Background(), src, ingest.Options{Archive: to, Now: seenAt, DryRun: true})
	if err != nil || res.Added() != 30 {
		t.Fatalf("added %d, err %v", res.Added(), err)
	}
	if _, err := os.Stat(to); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("dry run created the archive")
	}
}

func TestIngestRefusesToBuildOnADamagedArchive(t *testing.T) {
	c, to := newCore(t), newArchive(t)
	c.append(t, corridor, 3)
	mustRun(t, c.dir, to)
	if err := os.Remove(filepath.Join(to, "MANIFEST.json")); err != nil {
		t.Fatal(err)
	}
	c.append(t, corridor, 1)
	if _, err := run(t, c.dir, to); err == nil || !strings.Contains(err.Error(), "archive is damaged") {
		t.Fatalf("got %v", err)
	}
}

func TestIngestLeavesNoStagingBehind(t *testing.T) {
	to := newArchive(t)
	mustRun(t, fixtures, to)
	entries, err := os.ReadDir(filepath.Dir(to))
	if err != nil || len(entries) != 1 {
		t.Fatalf("%v %v", entries, err)
	}
}

func TestSourceFilesAreRefusedNotSkipped(t *testing.T) {
	for _, name := range []string{"test-fixture.ndjson", "PROVENANCE.ndjson", "A-B.NDJSON"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ingest.FromDir(dir); err == nil || !strings.Contains(err.Error(), "not a chain file name") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := ingest.FromDir(t.TempDir()); !errors.Is(err, corecheck.ErrNothingToVerify) {
		t.Errorf("empty source: got %v", err)
	}
}

func TestOversizedSourceFileIsRefusedUnread(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, corridor+".ndjson")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 64<<20+1); err != nil { // sparse
		t.Fatal(err)
	}
	if _, err := ingest.FromDir(dir); err == nil || !strings.Contains(err.Error(), "over the") {
		t.Fatalf("got %v", err)
	}
}
