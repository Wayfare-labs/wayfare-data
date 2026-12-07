package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

func TestExitCodes(t *testing.T) {
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "TEST-FIXTURE.ndjson"), []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"a chain that fails", []string{"verify", broken}, exitFailed},
		{"nothing to check", []string{"verify", empty}, exitUnknown},
		{"a failure outranks nothing to check", []string{"verify", empty, broken}, exitFailed},
		{"no directory given", []string{"verify"}, exitUnknown},
		{"unknown command", []string{"repair", empty}, exitUnknown},
		{"no arguments", nil, exitUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if got := run(context.Background(), tc.args, &out, &errOut); got != tc.want {
				t.Fatalf("exit %d, want %d; stderr: %s", got, tc.want, errOut.String())
			}
			if strings.Contains(out.String(), "ok ") {
				t.Fatalf("printed ok: %s", out.String())
			}
		})
	}
}

func TestReportLine(t *testing.T) {
	var out bytes.Buffer
	report(&out, corecheck.Chain{
		Corridor: "TEST-FIXTURE", Records: 2, FirstSeq: 4, LastSeq: 5,
		LastRecordedAt:      time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Head:                "sha256:abc",
		EarlierThanPrevious: []int64{5},
	})
	want := "ok   TEST-FIXTURE records=2 seq=4..5 latest=2026-01-02T03:04:05Z head=sha256:abc\n" +
		"note TEST-FIXTURE seq 5 is stamped earlier than the record before it\n"
	if out.String() != want {
		t.Fatalf("got\n%swant\n%s", out.String(), want)
	}
}
