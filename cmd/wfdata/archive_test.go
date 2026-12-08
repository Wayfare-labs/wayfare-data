package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtures = "../../testdata/core-window-synthetic"

func cli(args ...string) (int, string) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestIngestThenVerifyArchive(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "archive")

	code, out := cli("ingest", "-archive", archive, "-source", fixtures, "-dry-run")
	if code != exitOK || !strings.HasPrefix(out, "dry run, nothing written: 30 record(s)") {
		t.Fatalf("%d %s", code, out)
	}
	if code, out := cli("verify-archive", archive); code != exitUnknown {
		t.Fatalf("nothing there yet: %d %s", code, out)
	}

	code, out = cli("ingest", "-archive", archive, "-source", fixtures)
	if code != exitOK || !strings.HasPrefix(out, "ingest: 30 record(s) from directory\n") ||
		!strings.Contains(out, "TEST-PRICED seq 1..10 into chain-0001, 0 resealed") {
		t.Fatalf("%d %s", code, out)
	}
	if code, out := cli("verify-archive", "-previous", archive, archive); code != exitOK {
		t.Fatalf("%d %s", code, out)
	}

	if err := os.Remove(filepath.Join(archive, "MANIFEST.json")); err != nil {
		t.Fatal(err)
	}
	if code, out := cli("verify-archive", archive); code != exitFailed {
		t.Fatalf("damaged archive: %d %s", code, out)
	}
}

func TestIngestUsage(t *testing.T) {
	for _, args := range [][]string{
		{"ingest"},
		{"ingest", "-archive", "a"},
		{"ingest", "-source", fixtures},
		{"ingest", "-archive", "a", "-source", "b", "-git", "c"},
		{"verify-archive"},
	} {
		if code, _ := cli(args...); code != exitUnknown {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
