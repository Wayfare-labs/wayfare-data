package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The branch read by default is the one the core's workflow writes.
func TestDriftDefaultRefIsTheCoresMeasureBranch(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/Wayfare-labs/wayfare").Output()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), ".github", "workflows", "measure.yml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*MEASURE_BRANCH:\s*(\S+)\s*$`).FindSubmatch(data)
	if m == nil {
		t.Fatal("measure.yml no longer names MEASURE_BRANCH")
	}
	if want := "refs/remotes/origin/" + string(m[1]); defaultRefs[0] != want {
		t.Fatalf("default ref is %s, the core writes %s", defaultRefs[0], want)
	}
}
