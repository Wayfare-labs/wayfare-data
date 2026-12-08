package wayfaredata_test

import (
	"bytes"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	pinned  = regexp.MustCompile(`@[0-9a-f]{40}(\s|$)`)
	comment = regexp.MustCompile(`(?m)(^|\s)#.*$`)
)

// Actions are pinned to a commit, and no workflow runs a fork's pull request
// with this repository's permissions.
func TestWorkflowsArePinnedAndUnprivileged(t *testing.T) {
	files, err := filepath.Glob(".github/workflows/*.y*ml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimPrefix(strings.TrimSpace(line), "- ")
			if strings.HasPrefix(trimmed, "uses:") && !pinned.MatchString(trimmed) {
				t.Errorf("%s: action not pinned to a commit: %s", f, trimmed)
			}
		}
		// Comments may discuss these; only the configuration counts.
		config := comment.ReplaceAll(data, nil)
		for _, banned := range []string{"pull_request_target", "secrets.", "secrets: inherit", ": write"} {
			if bytes.Contains(config, []byte(banned)) {
				t.Errorf("%s: contains %q; a workflow that needs it must be reviewed and exempted here", f, banned)
			}
		}
	}
}

// Real records name their rate providers. None may be committed while the
// provider's terms forbid redistribution (docs/licensing.md).
func TestNoRealRecordsCommitted(t *testing.T) {
	checked := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || path == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := strings.ToLower(filepath.Ext(path)); ext != ".ndjson" && ext != ".json" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		for _, provider := range []string{"exchangerate-api", "currency-api", "floatrates"} {
			if bytes.Contains(data, []byte(provider)) {
				t.Errorf("%s names the rate provider %q", path, provider)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no data files were checked")
	}
}

// Hashing and verification stay the core's own code, reached through one
// package. Tests may import the core to build inputs.
func TestOnlyCorecheckImportsTheCore(t *testing.T) {
	checked := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		checked++
		for _, imp := range f.Imports {
			if strings.HasPrefix(imp.Path.Value, `"github.com/Wayfare-labs/wayfare/`) &&
				filepath.ToSlash(filepath.Dir(path)) != "internal/corecheck" {
				t.Errorf("%s imports the core directly: %s", path, imp.Path.Value)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no Go files were checked")
	}
}
