package ingest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

// maxChainBytes bounds one source file. A full window of 366 records at the
// sizes in docs/retention.md is about 4 MB.
const maxChainBytes = 64 << 20

// Source is the chains read from one place, and what to call that place.
type Source struct {
	Ref    string
	SHA    *string // the commit read, or nil when not read from one
	Chains map[string][]byte
}

// FromDir reads the chain files directly in dir.
func FromDir(dir string) (Source, error) {
	src := Source{Ref: "directory", Chains: map[string][]byte{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return src, fmt.Errorf("%w: %w", corecheck.ErrNothingToVerify, err)
	}
	for _, e := range entries {
		corridor, ok := corridorOf(e.Name())
		if !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return src, err
		}
		if err := checkFile(e.Name(), corridor, info.Mode().IsRegular(), info.Size()); err != nil {
			return src, err
		}
		if src.Chains[corridor], err = os.ReadFile(filepath.Join(dir, e.Name())); err != nil {
			return src, err
		}
	}
	if len(src.Chains) == 0 {
		return src, fmt.Errorf("%w: no chain files in %s", corecheck.ErrNothingToVerify, dir)
	}
	return src, nil
}

// corridorOf reports whether name looks like a chain file, in any case.
func corridorOf(name string) (string, bool) {
	ext := filepath.Ext(name)
	return strings.TrimSuffix(name, ext), strings.EqualFold(ext, ".ndjson")
}

// checkFile refuses a chain file rather than skipping it: a skipped file is a
// corridor silently not preserved.
func checkFile(name, corridor string, regular bool, size int64) error {
	switch {
	case name != corridor+".ndjson" || !corecheck.ValidCorridor(corridor):
		return fmt.Errorf("%q is not a chain file name", name)
	case !regular:
		return fmt.Errorf("%s: not a regular file", name)
	case size > maxChainBytes:
		return fmt.Errorf("%s: %d bytes is over the %d byte limit", name, size, maxChainBytes)
	}
	return nil
}
