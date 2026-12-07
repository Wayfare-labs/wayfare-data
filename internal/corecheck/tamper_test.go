package corecheck_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Wayfare-labs/wayfare/runstore"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

// replace swaps old for new in one line and fails if that changed nothing, so
// no case can pass because its tampering silently missed.
func replace(t *testing.T, line []byte, old, new string) []byte {
	t.Helper()
	out := bytes.Replace(line, []byte(old), []byte(new), 1)
	if bytes.Equal(out, line) {
		t.Fatalf("%q not found in line", old)
	}
	return out
}

func TestTamperedChainsAreRejected(t *testing.T) {
	// lines[0..2] hold seq 1 to 3, each ending in \n.
	cases := []struct {
		name   string
		tamper func(t *testing.T, lines [][]byte) [][]byte
		want   []string
	}{
		{"a digit changed", func(t *testing.T, l [][]byte) [][]byte {
			l[1] = replace(t, l[1], `"floor_loss_pct":"1.00"`, `"floor_loss_pct":"9.00"`)
			return l
		}, []string{"seq 2", "modified after it was written"}},
		{"middle record deleted", func(t *testing.T, l [][]byte) [][]byte {
			return [][]byte{l[0], l[2]}
		}, []string{"seq 3 follows seq 1"}},
		{"first record deleted", func(t *testing.T, l [][]byte) [][]byte {
			return l[1:]
		}, []string{"seq 2", "prev_hash"}},
		{"two records swapped", func(t *testing.T, l [][]byte) [][]byte {
			return [][]byte{l[0], l[2], l[1]}
		}, []string{"seq 3 follows seq 1"}},
		{"record repeated", func(t *testing.T, l [][]byte) [][]byte {
			return [][]byte{l[0], l[1], l[1], l[2]}
		}, []string{"seq 2 follows seq 2"}},
		{"last line cut short", func(t *testing.T, l [][]byte) [][]byte {
			l[2] = l[2][:len(l[2])/2]
			return l
		}, []string{"line 3", "after seq 2", "not a record"}},
		{"unknown version appended", func(t *testing.T, l [][]byte) [][]byte {
			next := replace(t, l[2], `"version":6,"seq":3`, `"version":9,"seq":4`)
			return append(l, next)
		}, []string{"seq 4", "record version 9"}},
		// The next two pass the core's reader: neither changes a decoded field.
		{"field added", func(t *testing.T, l [][]byte) [][]byte {
			l[1] = replace(t, l[1], `"seq":2,`, `"seq":2,"note":"x",`)
			return l
		}, []string{"seq 2", "bytes differ"}},
		{"key repeated with another value", func(t *testing.T, l [][]byte) [][]byte {
			l[1] = replace(t, l[1], `"floor_loss_pct":`, `"floor_loss_pct":"9.00","floor_loss_pct":`)
			return l
		}, []string{"seq 2", "bytes differ"}},
		{"CRLF line endings", func(t *testing.T, l [][]byte) [][]byte {
			for i := range l {
				l[i] = replace(t, l[i], "\n", "\r\n")
			}
			return l
		}, []string{"seq 1", "bytes differ"}},
		{"NUL byte", func(t *testing.T, l [][]byte) [][]byte {
			l[1] = replace(t, l[1], `"seq":2`, "\"seq\":2\x00")
			return l
		}, []string{"line 2", "not a record"}},
		{"huge run of whitespace", func(t *testing.T, l [][]byte) [][]byte {
			l[1] = replace(t, l[1], `"seq":2,`, `"seq":2,`+strings.Repeat(" ", 10<<20))
			return l
		}, []string{"line 2", "too long"}},
		{"emptied", func(t *testing.T, l [][]byte) [][]byte {
			return nil
		}, []string{"holds no records"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeChain(t, dir)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			lines := bytes.SplitAfter(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
			lines[len(lines)-1] = append(lines[len(lines)-1], '\n')

			if err := os.WriteFile(path, bytes.Join(tc.tamper(t, lines), nil), 0o644); err != nil {
				t.Fatal(err)
			}
			err = corecheck.VerifyDir(context.Background(), dir)
			if err == nil {
				t.Fatal("verified")
			}
			if errors.Is(err, corecheck.ErrNothingToVerify) {
				t.Fatalf("reported as nothing to verify, not as a failure: %v", err)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error does not mention %q: %v", w, err)
				}
			}
		})
	}
}

// The core's reader exits successfully on each of these.
func TestNothingToVerifyIsNotAPass(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	otherFiles := t.TempDir()
	if err := os.WriteFile(filepath.Join(otherFiles, "notes.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"missing directory": missing,
		"empty directory":   t.TempDir(),
		"no chain files":    otherFiles,
	} {
		t.Run(name, func(t *testing.T) {
			if err := corecheck.VerifyDir(context.Background(), dir); !errors.Is(err, corecheck.ErrNothingToVerify) {
				t.Fatalf("got %v, want ErrNothingToVerify", err)
			}
		})
	}
	if _, err := os.Stat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("verifying created the missing directory (stat: %v)", err)
	}
}

func TestMisplacedChainFilesAreRejected(t *testing.T) {
	cases := map[string]struct{ rename, want string }{
		"lower-case name":   {"test-fixture.ndjson", "must be named TEST-FIXTURE.ndjson"},
		"upper-case suffix": {"TEST-FIXTURE.NDJSON", "must be named"},
		"another corridor":  {"TEST-OTHER.ndjson", `belongs to corridor "TEST-FIXTURE"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeChain(t, dir)
			if err := os.Rename(path, filepath.Join(dir, tc.rename)); err != nil {
				t.Fatal(err)
			}
			err := corecheck.VerifyDir(context.Background(), dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error mentioning %q", err, tc.want)
			}
		})
	}
}

func TestSymlinkedChainIsRejected(t *testing.T) {
	real := writeChain(t, t.TempDir())
	dir := t.TempDir()
	if err := os.Symlink(real, filepath.Join(dir, "TEST-FIXTURE"+runstore.FileExt)); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}
	err := corecheck.VerifyDir(context.Background(), dir)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("got %v", err)
	}
}

func TestMissingFinalNewlineIsAccepted(t *testing.T) {
	dir := t.TempDir()
	path := writeChain(t, dir)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.TrimSuffix(data, []byte("\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := corecheck.VerifyDir(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
}

// A chain cut at the end is still a valid chain. This test records that limit,
// so nobody reads a pass as proof that nothing was removed.
func TestTruncationIsNotDetected(t *testing.T) {
	dir := t.TempDir()
	path := writeChain(t, dir)
	full, err := corecheck.Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	if err := os.WriteFile(path, bytes.Join(lines[:2], nil), 0o644); err != nil {
		t.Fatal(err)
	}
	cut, err := corecheck.Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if cut[0].Records != 2 || cut[0].Head == full[0].Head {
		t.Fatalf("records %d, head %s: the count and head must show the difference", cut[0].Records, cut[0].Head)
	}
}

// Any bytes at all must give an answer, never a panic.
func FuzzInspect(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("{}\n"))
	f.Add([]byte(`{"version":6,"seq":1,"corridor":"TEST-FIXTURE"}` + "\n"))
	f.Add([]byte("null\n\r\n\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "TEST-FIXTURE.ndjson"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		chains, err := corecheck.Inspect(context.Background(), dir)
		if err == nil && len(chains) != 1 {
			t.Fatalf("passed with %d chains", len(chains))
		}
	})
}

// A record stamped before its predecessor still verifies, and is reported.
func TestEarlierTimestampIsReported(t *testing.T) {
	dir := t.TempDir()
	prev := runstore.GenesisPrevHash
	var out bytes.Buffer
	for i, hour := range []int{6, 0, 12} {
		r := runstore.Record{
			Version: runstore.Version, Seq: int64(i + 1), Corridor: "TEST-FIXTURE", PrevHash: prev,
			RecordedAt: time.Date(2026, 1, 1, hour, 0, 0, 0, time.UTC),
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
	if err := os.WriteFile(filepath.Join(dir, "TEST-FIXTURE.ndjson"), out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	chains, err := corecheck.Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := chains[0].EarlierThanPrevious; !slices.Equal(got, []int64{2}) {
		t.Fatalf("reported %v, want [2]", got)
	}
}
