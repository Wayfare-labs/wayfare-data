package corecheck_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Wayfare-labs/wayfare/runstore"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

var update = flag.Bool("update", false, "rewrite the synthetic fixtures (make fixtures; never in CI)")

const (
	testdata   = "../../testdata"
	fixtureDir = "core-window-synthetic"
)

type manifest struct {
	Files []manifestFile `json:"files"`
}

type manifestFile struct {
	Path   string `json:"path"`
	Source string `json:"source"`
	Date   string `json:"date"`
	SHA256 string `json:"sha256"`
}

// syntheticChain builds ten invented records. Record versions step from 1 up to
// the current one, as a long-lived store's would. Append always stamps the
// current version, so older ones are sealed here with the core's own Seal.
func syntheticChain(t *testing.T, corridor, integrity, lossPct string) []byte {
	t.Helper()
	versions := []int{1, 3, 3, 4, 4, 4, 5, runstore.Version, runstore.Version, runstore.Version}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	var out bytes.Buffer
	prev := runstore.GenesisPrevHash
	for i, v := range versions {
		r := runstore.Record{
			Version:    v,
			Seq:        int64(i + 1),
			RecordedAt: start.Add(time.Duration(i) * 6 * time.Hour),
			Corridor:   corridor,
			Integrity:  integrity,
			DependsOn:  []string{},
			Reference: runstore.Reference{
				Mid: "100.00", Source: "invented-provider", AsOf: "2026-01-01", ScoredAgainst: "invented-provider",
			},
			FloorLossPct: lossPct,
			WorstLossPct: lossPct,
			Finding:      "invented record for tests, not a measurement",
			Rungs:        []runstore.Rung{},
			PrevHash:     prev,
		}
		if err := r.Seal(); err != nil {
			t.Fatal(err)
		}
		line, err := json.Marshal(&r)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(line, '\n'))
		prev = r.Hash
	}
	return out.Bytes()
}

func buildFixtures(t *testing.T) map[string][]byte {
	t.Helper()
	return map[string][]byte{
		fixtureDir + "/TEST-DERIVATIVE.ndjson": syntheticChain(t, "TEST-DERIVATIVE", "DERIVATIVE", "2.50"),
		fixtureDir + "/TEST-NOMARKET.ndjson":   syntheticChain(t, "TEST-NOMARKET", "NO-MARKET", ""),
		fixtureDir + "/TEST-PRICED.ndjson":     syntheticChain(t, "TEST-PRICED", "DIRECT", "1.00"),
		shapeFile:                              fullRecord(t),
	}
}

func sum(data []byte) string {
	h := sha256.Sum256(data) // of a fixture file, not of a record
	return hex.EncodeToString(h[:])
}

func TestUpdateFixtures(t *testing.T) {
	if !*update {
		t.Skip("run with -update to rewrite testdata")
	}
	// A fixture whose bytes did not change keeps the date it was first made.
	dates := map[string]manifestFile{}
	if _, err := os.Stat(filepath.Join(testdata, "MANIFEST.json")); err == nil {
		for _, f := range readManifest(t).Files {
			dates[f.Path] = f
		}
	}
	var m manifest
	built := buildFixtures(t)
	for _, path := range slices.Sorted(maps.Keys(built)) {
		full := filepath.Join(testdata, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, built[path], 0o644); err != nil {
			t.Fatal(err)
		}
		date := time.Now().UTC().Format(time.DateOnly)
		if old, ok := dates[path]; ok && old.SHA256 == sum(built[path]) {
			date = old.Date
		}
		m.Files = append(m.Files, manifestFile{
			Path:   path,
			Source: "synthetic: internal/corecheck tests, sealed with the pinned core",
			Date:   date,
			SHA256: sum(built[path]),
		})
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testdata, "MANIFEST.json"), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readManifest(t *testing.T) manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdata, "MANIFEST.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Every file under testdata is listed with its hash, and nothing else is there.
func TestFixturesMatchManifest(t *testing.T) {
	listed := map[string]string{}
	for _, f := range readManifest(t).Files {
		if f.Source == "" || f.Date == "" {
			t.Errorf("%s: source and date are required", f.Path)
		}
		listed[f.Path] = f.SHA256
	}
	found, err := filepath.Glob(filepath.Join(testdata, "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != len(listed) || len(found) == 0 {
		t.Errorf("%d fixture files, %d listed", len(found), len(listed))
	}
	for _, path := range found {
		rel, err := filepath.Rel(testdata, path)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := sum(data); got != listed[filepath.ToSlash(rel)] {
			t.Errorf("%s: sha256 %s does not match the manifest", rel, got)
		}
	}
}

// If the pinned core ever encodes or hashes a record differently, rebuilding
// the fixtures stops matching the committed bytes.
func TestPinnedCoreStillWritesTheSameBytes(t *testing.T) {
	for name, want := range buildFixtures(t) {
		got, err := os.ReadFile(filepath.Join(testdata, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: the core now produces different bytes", name)
		}
	}
}

func TestFixturesVerify(t *testing.T) {
	chains, err := corecheck.Inspect(context.Background(), filepath.Join(testdata, fixtureDir))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range chains {
		got = append(got, fmt.Sprintf("%s %d", c.Corridor, c.Records))
	}
	want := []string{"TEST-DERIVATIVE 10", "TEST-NOMARKET 10", "TEST-PRICED 10"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A core schema bump must be noticed and acknowledged here.
func TestCoreRecordVersionRangeUnchanged(t *testing.T) {
	if runstore.LegacyVersion != 1 || runstore.Version != 6 {
		t.Fatalf("core record versions are now %d to %d; this repository was built for 1 to 6",
			runstore.LegacyVersion, runstore.Version)
	}
}
