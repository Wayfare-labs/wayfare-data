// Drift tests for docs/contract-with-wayfare.md. They read the core at the
// pinned version, offline. `make drift REF=...` runs them against another one.

package wayfaredata_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wayfare-labs/wayfare/monitor"
	"github.com/Wayfare-labs/wayfare/runstore"
)

const syntheticChains = "testdata/core-window-synthetic"

func TestDriftCoreConstants(t *testing.T) {
	// Each of these is quoted in a document or built into a decision here.
	if runstore.MaxWindow != 366 {
		t.Errorf("MaxWindow is %d: the rotation dates in ADR 0002 are wrong", runstore.MaxWindow)
	}
	if monitor.DefaultInterval != 6*time.Hour {
		t.Errorf("DefaultInterval is %s: the cadence in docs/retention.md is wrong", monitor.DefaultInterval)
	}
	if runstore.ClockSkewTolerance != 2*time.Minute {
		t.Errorf("ClockSkewTolerance is %s", runstore.ClockSkewTolerance)
	}
	if runstore.FileExt != ".ndjson" {
		t.Errorf("FileExt is %q", runstore.FileExt)
	}
}

func TestDriftMeasureWorkflow(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/Wayfare-labs/wayfare").Output()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), ".github", "workflows", "measure.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for text, why := range map[string]string{
		"MEASURE_BRANCH: automation/measure": "the branch the ingest reads",
		`cron: "0 */6 * * *"`:                "the six-hour cadence",
		"wayfared -rotate-store":             "rotation runs on every sweep (ADR 0002)",
		"git add -A -- data":                 "records live under data/",
		"--force-with-lease=":                "the branch is force-pushed (ADR 0001, T-D3)",
	} {
		if !bytes.Contains(data, []byte(text)) {
			t.Errorf("measure.yml no longer contains %q: %s", text, why)
		}
	}
}

// The pinned core's own command must accept what this repository accepts, and
// reject an altered chain.
func TestDriftCoreCommand(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "wayfared")
	build := exec.Command("go", "build", "-o", bin, "github.com/Wayfare-labs/wayfare/cmd/wayfared")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the pinned core: %v\n%s", err, out)
	}

	run := func(args ...string) (int, string) {
		out, err := exec.Command(bin, args...).CombinedOutput()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), string(out)
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0, string(out)
	}

	// A copy: the core's store may create or write in the directory it opens.
	data := t.TempDir()
	if err := os.CopyFS(data, os.DirFS(syntheticChains)); err != nil {
		t.Fatal(err)
	}
	if code, out := run("-verify-store", "-data", data); code != 0 || !strings.Contains(out, "TEST-PRICED: 10 records") {
		t.Errorf("-verify-store: exit %d\n%s", code, out)
	}
	if code, out := run("-export", "TEST-PRICED", "-format", "csv", "-data", data); code != 0 {
		t.Errorf("-export: exit %d\n%s", code, out)
	}
	if code, out := run("-export", "TEST-MISSING", "-format", "csv", "-data", data); code != 2 {
		t.Errorf("-export of an unknown corridor: exit %d, want 2\n%s", code, out)
	}

	path := filepath.Join(data, "TEST-PRICED.ndjson")
	chain, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	altered := bytes.Replace(chain, []byte(`"floor_loss_pct":"1.00"`), []byte(`"floor_loss_pct":"9.00"`), 1)
	if bytes.Equal(altered, chain) {
		t.Fatal("nothing altered")
	}
	if err := os.WriteFile(path, altered, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := run("-verify-store", "-data", data); code != 1 {
		t.Errorf("-verify-store on an altered chain: exit %d, want 1\n%s", code, out)
	}
}
