package corecheck_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wayfare-labs/wayfare/runstore"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

// writeChain builds a three-record chain with the core's own store. The
// records are synthetic and the corridor name is deliberately not a real one.
func writeChain(t *testing.T, dir string) string {
	t.Helper()
	store, err := runstore.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 3 {
		r := &runstore.Record{
			Corridor:     "TEST-FIXTURE",
			RecordedAt:   start.Add(time.Duration(i) * 6 * time.Hour),
			FloorLossPct: "1.00",
		}
		if err := store.Append(context.Background(), r); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "TEST-FIXTURE"+runstore.FileExt)
}

func TestVerifyRejectsTamperedChain(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := writeChain(t, dir)

	// Without this, a verifier that rejects everything would pass.
	if err := corecheck.VerifyDir(ctx, dir); err != nil {
		t.Fatalf("untouched chain: got %v, want nil", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	altered := bytes.Replace(lines[1],
		[]byte(`"floor_loss_pct":"1.00"`), []byte(`"floor_loss_pct":"1.01"`), 1)
	if bytes.Equal(altered, lines[1]) {
		t.Fatal("tampering did not change the second record")
	}
	lines[1] = altered
	if err := os.WriteFile(path, bytes.Join(lines, nil), 0o644); err != nil {
		t.Fatal(err)
	}

	err = corecheck.VerifyDir(ctx, dir)
	if err == nil {
		t.Fatal("tampered chain verified")
	}
	if !strings.Contains(err.Error(), "seq 2") {
		t.Fatalf("error does not name the altered record (seq 2): %v", err)
	}
}
