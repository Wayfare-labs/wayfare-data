package ingest_test

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
	"github.com/Wayfare-labs/wayfare-data/internal/ingest"
)

const measureRef = "refs/heads/automation/measure"

var refs = []string{measureRef, "refs/heads/main"}

// repo is a throwaway stand-in for a clone of the core.
type repo struct {
	t    *testing.T
	dir  string
	core *core
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	dir := t.TempDir()
	r := &repo{t: t, dir: dir, core: &core{dir: filepath.Join(dir, "data")}}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir}, args...)...)
	// Independent of the developer's own git configuration.
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) commit(message string) string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return r.git("rev-parse", "HEAD")
}

func (r *repo) ingest(to string) (ingest.Source, ingest.Result, error) {
	r.t.Helper()
	src, err := ingest.FromGit(context.Background(), r.dir, refs)
	if err != nil {
		return src, ingest.Result{}, err
	}
	res, err := ingest.Run(context.Background(), src, ingest.Options{Archive: to, Now: seenAt, RunID: "42"})
	return src, res, err
}

// Scenario 8: the branch is replaced by a new commit holding the same records.
func TestIngestSurvivesBranchRewrittenWithSameRecords(t *testing.T) {
	r, to := newRepo(t), newArchive(t)
	r.core.append(t, corridor, 3)
	first := r.commit("sweep")
	r.git("update-ref", measureRef, first)
	if _, res, err := r.ingest(to); err != nil || res.Added() != 3 {
		t.Fatalf("added %d, err %v", res.Added(), err)
	}
	entry := load(t, to, corridor).Entries[0]
	if entry.CoreSHA == nil || *entry.CoreSHA != first || entry.CoreRef != measureRef || *entry.IngestRun != "42" {
		t.Fatalf("provenance %+v", entry)
	}
	before := tree(t, to)

	rewritten := r.git("commit-tree", first+"^{tree}", "-m", "same data, new commit")
	r.git("update-ref", measureRef, rewritten)
	src, res, err := r.ingest(to)
	if err != nil || *src.SHA != rewritten || res.Added() != 0 || !maps.Equal(before, tree(t, to)) {
		t.Fatalf("sha %s added %d err %v", *src.SHA, res.Added(), err)
	}
}

// Scenario 9.
func TestIngestFallsBackToMainWhenBranchIsMissing(t *testing.T) {
	r, to := newRepo(t), newArchive(t)
	r.core.append(t, corridor, 2)
	head := r.commit("data on main")
	src, res, err := r.ingest(to)
	if err != nil || src.Ref != "refs/heads/main" || *src.SHA != head || res.Added() != 2 {
		t.Fatalf("ref %s added %d err %v", src.Ref, res.Added(), err)
	}
}

func TestBrokenBranchStopsInsteadOfFallingBack(t *testing.T) {
	r, to := newRepo(t), newArchive(t)
	r.core.append(t, corridor, 2)
	r.commit("good data on main")
	if err := os.WriteFile(r.core.file(corridor), []byte("not a record\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.git("checkout", "-q", "-b", "automation/measure")
	r.commit("broken")
	if _, _, err := r.ingest(to); err == nil || !strings.Contains(err.Error(), "does not verify") {
		t.Fatalf("got %v", err)
	}
	if len(tree(t, to)) != 0 {
		t.Fatal("something was written")
	}
}

func TestGitSourceReadsTheCommitNotTheWorkingTree(t *testing.T) {
	r := newRepo(t)
	r.core.append(t, corridor, 1)
	r.commit("one record")
	r.core.append(t, corridor, 1) // uncommitted
	src, err := ingest.FromGit(context.Background(), r.dir, refs)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(src.Chains[corridor]), "\n"); n != 1 {
		t.Fatalf("read %d records", n)
	}
}

func TestGitSourceRefusals(t *testing.T) {
	r := newRepo(t)
	if err := os.MkdirAll(r.core.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hostname", r.core.file(corridor)); err != nil {
		t.Skip(err)
	}
	r.commit("a symlink in data/")
	ctx := context.Background()

	if _, err := ingest.FromGit(ctx, r.dir, refs); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("symlink: got %v", err)
	}
	// A ref that looks like a flag is only a ref that does not exist.
	_, err := ingest.FromGit(ctx, r.dir, []string{"--output=/tmp/x"})
	if !errors.Is(err, corecheck.ErrNothingToVerify) {
		t.Errorf("flag-like ref: got %v", err)
	}
	if _, err := ingest.FromGit(ctx, t.TempDir(), refs); !errors.Is(err, corecheck.ErrNothingToVerify) {
		t.Errorf("not a repository: got %v", err)
	}
}
