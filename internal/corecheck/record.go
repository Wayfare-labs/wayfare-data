package corecheck

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/Wayfare-labs/wayfare/runstore"
)

// CorePin is the version of the core this module is built against. A test
// holds it equal to go.mod.
const CorePin = "v0.0.0-20261202105224-5c6f4fe626cc"

// Genesis is the prev_hash of the first record in any chain.
const Genesis = runstore.GenesisPrevHash

// Corridor names become file and directory names, so only two asset codes
// joined by a hyphen are accepted.
var corridorName = regexp.MustCompile(`^[A-Z0-9]{1,12}-[A-Z0-9]{1,12}$`)

// ValidCorridor reports whether name is safe to use as a corridor.
func ValidCorridor(name string) bool { return corridorName.MatchString(name) }

// Record is one record from a chain that verified.
type Record struct {
	Corridor   string
	Seq        int64
	RecordedAt time.Time
	PrevHash   string
	Hash       string
	// Line is the record as stored, without its newline.
	Line []byte
}

// ReadChain verifies the contents of one chain file, with every check Inspect
// makes, and returns its records in order.
func ReadChain(ctx context.Context, corridor string, data []byte) ([]Record, error) {
	if !ValidCorridor(corridor) {
		return nil, fmt.Errorf("%q is not a corridor name", corridor)
	}
	// The core verifies directories, not byte slices.
	dir, err := os.MkdirTemp("", "wfdata-chain-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, corridor+runstore.FileExt), data, 0o600); err != nil {
		return nil, err
	}
	if _, err := Inspect(ctx, dir); err != nil {
		return nil, err
	}

	var out []Record
	for _, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		r, err := decode(line)
		if err != nil {
			return nil, err
		}
		out = append(out, wrap(r, bytes.Clone(line)))
	}
	return out, nil
}

// SameContent reports whether two records hold the same measurement: equal in
// every field except prev_hash and hash, which rotation rewrites.
func SameContent(a, b Record) (bool, error) {
	blank := func(rec Record) ([]byte, error) {
		r, err := decode(rec.Line)
		if err != nil {
			return nil, err
		}
		r.PrevHash, r.Hash = "", ""
		return json.Marshal(r)
	}
	x, err := blank(a)
	if err != nil {
		return false, err
	}
	y, err := blank(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(x, y), nil
}

// Reseal returns rec linked after prevHash, hashed by the core's Seal. Nothing
// but prev_hash and hash changes.
func Reseal(rec Record, prevHash string) (Record, error) {
	r, err := decode(rec.Line)
	if err != nil {
		return Record{}, err
	}
	r.PrevHash = prevHash
	if err := r.Seal(); err != nil {
		return Record{}, err
	}
	line, err := json.Marshal(r)
	if err != nil {
		return Record{}, err
	}
	return wrap(r, line), nil
}

func decode(line []byte) (*runstore.Record, error) {
	var r runstore.Record
	if err := json.Unmarshal(line, &r); err != nil {
		return nil, fmt.Errorf("not a record: %w", err)
	}
	return &r, nil
}

func wrap(r *runstore.Record, line []byte) Record {
	return Record{
		Corridor: r.Corridor, Seq: r.Seq, RecordedAt: r.RecordedAt.UTC(),
		PrevHash: r.PrevHash, Hash: r.Hash, Line: line,
	}
}
