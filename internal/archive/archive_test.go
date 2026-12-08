package archive_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wayfare-labs/wayfare/runstore"

	"github.com/Wayfare-labs/wayfare-data/internal/archive"
	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

const corridor = "TEST-FIXTURE"

var (
	chainFile = archive.ChainPath(corridor, "chain-0001")
	provFile  = archive.ProvenancePath(corridor)
)

func put(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, root, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// keep drops all but the first n lines of a file.
func keep(t *testing.T, root, rel string, n int) {
	t.Helper()
	lines := bytes.SplitAfter(get(t, root, rel), []byte("\n"))
	put(t, root, rel, bytes.Join(lines[:n], nil))
}

// valid writes a correct three-record archive by hand.
func valid(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	store, err := runstore.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		err := store.Append(context.Background(), &runstore.Record{
			Corridor:   corridor,
			RecordedAt: time.Date(2026, 1, 1, 6*i, 0, 0, 0, time.UTC),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	data := get(t, src, corridor+".ndjson")
	records, err := corecheck.ReadChain(context.Background(), corridor, data)
	if err != nil {
		t.Fatal(err)
	}
	var prov bytes.Buffer
	for _, r := range records {
		line, err := json.Marshal(archive.RecordEntry{
			V: 1, Kind: "record", Corridor: corridor, Seq: r.Seq, ArchiveHash: r.Hash, CoreHash: r.Hash,
			IdenticalToCore: true, CoreRef: "test", FirstSeenAt: "2026-01-02T00:00:00Z", Chain: "chain-0001",
		})
		if err != nil {
			t.Fatal(err)
		}
		prov.Write(append(line, '\n'))
	}
	root := t.TempDir()
	put(t, root, chainFile, data)
	put(t, root, provFile, prov.Bytes())
	if err := archive.WriteManifest(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestValidArchiveVerifies(t *testing.T) {
	m, err := archive.Verify(context.Background(), valid(t))
	if err != nil {
		t.Fatal(err)
	}
	// Sorted by path: provenance, then the chain.
	if len(m.Files) != 2 || m.Files[0].Records != 0 || m.Files[1].Records != 3 {
		t.Fatalf("manifest: %+v", m.Files)
	}
}

func TestBrokenArchivesAreRejected(t *testing.T) {
	cases := map[string]struct {
		damage func(t *testing.T, root string)
		want   string
	}{
		"stray file in a subdirectory": {func(t *testing.T, root string) {
			put(t, root, corridor+"/chain-0001/old/"+corridor+".ndjson", []byte("x\n"))
		}, "not part of the archive layout"},
		"stray file at the top": {func(t *testing.T, root string) {
			put(t, root, "notes.txt", []byte("x\n"))
		}, "not part of the archive layout"},
		"symlink": {func(t *testing.T, root string) {
			if err := os.Symlink("/etc/hostname", filepath.Join(root, "link")); err != nil {
				t.Skip(err)
			}
		}, "not a regular file"},
		"chain numbering skipped": {func(t *testing.T, root string) {
			from := filepath.Join(root, corridor, "chain-0001")
			if err := os.Rename(from, filepath.Join(root, corridor, "chain-0002")); err != nil {
				t.Fatal(err)
			}
		}, "expected chain-0001"},
		"record removed from the end": {func(t *testing.T, root string) {
			keep(t, root, chainFile, 2)
		}, "records are missing"},
		"record and provenance removed": {func(t *testing.T, root string) {
			keep(t, root, chainFile, 2)
			keep(t, root, provFile, 2)
		}, "MANIFEST.json does not describe"},
		"provenance line removed": {func(t *testing.T, root string) {
			keep(t, root, provFile, 2)
		}, "seq 3 has no provenance entry"},
		"provenance field added": {func(t *testing.T, root string) {
			data := bytes.Replace(get(t, root, provFile), []byte(`"seq":1,`), []byte(`"seq":1,"x":1,`), 1)
			put(t, root, provFile, data)
		}, "unknown field"},
		"provenance claims identity falsely": {func(t *testing.T, root string) {
			data := bytes.Replace(get(t, root, provFile),
				[]byte(`"identical_to_core":true`), []byte(`"identical_to_core":false`), 1)
			put(t, root, provFile, data)
		}, "contradicts itself"},
		"undeclared gap": {func(t *testing.T, root string) {
			records, err := corecheck.ReadChain(context.Background(), corridor, get(t, root, chainFile))
			if err != nil {
				t.Fatal(err)
			}
			head, err := corecheck.Reseal(records[1], corecheck.Genesis)
			if err != nil {
				t.Fatal(err)
			}
			put(t, root, chainFile, append(head.Line, '\n'))
		}, "without a matching gap entry"},
		"gap entry with no gap": {func(t *testing.T, root string) {
			line := `{"v":1,"kind":"gap","corridor":"TEST-FIXTURE","from_seq":9,"to_seq":9,"detected_at":"","reason":""}` + "\n"
			put(t, root, provFile, append(get(t, root, provFile), line...))
		}, "matches no break"},
		"no final newline": {func(t *testing.T, root string) {
			put(t, root, chainFile, bytes.TrimSuffix(get(t, root, chainFile), []byte("\n")))
		}, "does not end with a newline"},
		"manifest removed": {func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, "MANIFEST.json")); err != nil {
				t.Fatal(err)
			}
		}, "MANIFEST.json"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := valid(t)
			tc.damage(t, root)
			_, err := archive.Verify(context.Background(), root)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error mentioning %q", err, tc.want)
			}
		})
	}
}

func TestEmptyArchiveIsNotAPass(t *testing.T) {
	for _, root := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
		if _, err := archive.Verify(context.Background(), root); !errors.Is(err, corecheck.ErrNothingToVerify) {
			t.Errorf("%s: got %v", root, err)
		}
	}
}

// Someone who shortens a chain and rewrites provenance and manifest to match
// passes Verify. Only an earlier copy shows it.
func TestShortenedArchiveIsCaughtOnlyAgainstAnEarlierCopy(t *testing.T) {
	before, after := valid(t), valid(t)
	if err := archive.AppendOnly(before, after); err != nil {
		t.Fatal(err)
	}
	keep(t, after, chainFile, 2)
	keep(t, after, provFile, 2)
	if err := archive.WriteManifest(context.Background(), after); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Verify(context.Background(), after); err != nil {
		t.Fatalf("expected the forged archive to verify on its own: %v", err)
	}
	if err := archive.AppendOnly(before, after); err == nil {
		t.Fatal("shortened archive passed the append-only check")
	}
	if err := archive.AppendOnly(after, before); err != nil {
		t.Fatalf("adding records is allowed: %v", err)
	}
	removed := valid(t)
	if err := os.RemoveAll(filepath.Join(removed, corridor)); err != nil {
		t.Fatal(err)
	}
	if err := archive.AppendOnly(before, removed); err == nil || !strings.Contains(err.Error(), "was removed") {
		t.Fatalf("got %v", err)
	}
	if err := archive.AppendOnly(t.TempDir(), before); !errors.Is(err, corecheck.ErrNothingToVerify) {
		t.Fatalf("comparing with nothing: got %v", err)
	}
}

// Any provenance bytes give an answer, never a panic.
func FuzzProvenance(f *testing.F) {
	f.Add([]byte("{}\n"))
	f.Add([]byte(`{"v":1,"kind":"gap","corridor":"TEST-FIXTURE","from_seq":-1,"to_seq":-9}` + "\n"))
	f.Add([]byte(`{"v":1,"kind":"record","corridor":"TEST-FIXTURE"}{}` + "\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		root := t.TempDir()
		put(t, root, provFile, append(data, '\n'))
		corridors, err := archive.Load(context.Background(), root)
		if err == nil && len(corridors[corridor].Entries) != 0 {
			t.Fatal("accepted a provenance entry for a record that does not exist")
		}
	})
}

// A change to history that leaves the archive valid by itself.
func TestRewrittenProvenanceIsCaughtAgainstAnEarlierCopy(t *testing.T) {
	before, after := valid(t), valid(t)
	data := bytes.ReplaceAll(get(t, after, provFile), []byte("2026-01-02T"), []byte("2025-01-02T"))
	put(t, after, provFile, data)
	if err := archive.WriteManifest(context.Background(), after); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Verify(context.Background(), after); err != nil {
		t.Fatalf("expected the rewritten archive to verify on its own: %v", err)
	}
	if err := archive.AppendOnly(before, after); err == nil {
		t.Fatal("rewrite passed the append-only check")
	}
}
