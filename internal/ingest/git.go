package ingest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

// FromGit reads data/ from a commit in a local clone of the core. The refs are
// tried in order, and a later one is used only when an earlier one does not
// exist. A ref that exists but holds bad data is returned as it is, so that
// verification fails loudly instead of falling back past it.
func FromGit(ctx context.Context, repo string, refs []string) (Source, error) {
	src := Source{Chains: map[string][]byte{}}
	if _, err := git(ctx, repo, "rev-parse", "--git-dir"); err != nil {
		return src, fmt.Errorf("%w: %w", corecheck.ErrNothingToVerify, err)
	}
	var sha string
	for _, ref := range refs {
		// --end-of-options keeps a ref that starts with "-" from being read
		// as a flag.
		out, err := git(ctx, repo, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			continue // no such ref
		}
		if err != nil {
			return src, err
		}
		sha, src.Ref = strings.TrimSpace(string(out)), ref
		break
	}
	if sha == "" {
		return src, fmt.Errorf("%w: none of %v exists in %s", corecheck.ErrNothingToVerify, refs, repo)
	}
	src.SHA = &sha

	// Everything below names the commit, never the ref, which may move.
	listing, err := git(ctx, repo, "ls-tree", "-z", "-l", sha, "data/")
	if err != nil {
		return src, err
	}
	for _, entry := range bytes.Split(listing, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		// <mode> <type> <object> <size>\t<path>
		meta, path, ok := strings.Cut(string(entry), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 4 {
			return src, fmt.Errorf("unexpected ls-tree line %q", entry)
		}
		name := strings.TrimPrefix(path, "data/")
		corridor, isChain := corridorOf(name)
		if !isChain {
			continue
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			return src, fmt.Errorf("%s: not a file", name)
		}
		regular := fields[0] == "100644" || fields[0] == "100755"
		if err := checkFile(name, corridor, regular, size); err != nil {
			return src, err
		}
		if src.Chains[corridor], err = git(ctx, repo, "cat-file", "blob", fields[2]); err != nil {
			return src, err
		}
	}
	if len(src.Chains) == 0 {
		return src, fmt.Errorf("%w: no chain files in data/ at %s", corecheck.ErrNothingToVerify, sha)
	}
	return src, nil
}

func git(ctx context.Context, repo string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...)
	// Replace refs would let a clone substitute one object for another.
	cmd.Env = append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
