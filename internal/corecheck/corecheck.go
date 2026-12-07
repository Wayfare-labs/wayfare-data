// Package corecheck is the one place this module touches the core repository.
// Hashing and chain verification go through here so that they are performed by
// the core's own code, not by a copy of it.
//
// The core's reader is written for the store that produced the files. Checking
// a copy someone else holds needs more: runstore.Open accepts a missing
// directory, skips a chain file whose name is not upper case, and ignores JSON
// fields it does not know. Each of those is refused here before the core is
// asked about hashes and links.
package corecheck

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wayfare-labs/wayfare/runstore"
)

// ErrNothingToVerify means there was no chain to check. It is not a pass and
// says nothing about the data.
var ErrNothingToVerify = errors.New("nothing to verify")

// maxLine matches the largest line the core's reader accepts.
const maxLine = 8 * 1024 * 1024

// Chain describes one corridor chain that passed every check.
type Chain struct {
	Corridor        string
	Records         int
	FirstSeq        int64
	LastSeq         int64
	FirstRecordedAt time.Time
	LastRecordedAt  time.Time
	// Head is the hash of the last record. A verified chain cannot show that
	// records were cut from its end; comparing Head and Records with a copy
	// published elsewhere can.
	Head string
	// EarlierThanPrevious lists records stamped before the record ahead of
	// them. Reported, not rejected: the core tolerates some clock skew.
	EarlierThanPrevious []int64
}

// VerifyDir checks every chain in a run store directory.
func VerifyDir(ctx context.Context, dir string) error {
	_, err := Inspect(ctx, dir)
	return err
}

// Inspect verifies every chain in dir and describes each one, in file name
// order. It never writes, and never creates dir.
func Inspect(ctx context.Context, dir string) ([]Chain, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s does not exist", ErrNothingToVerify, dir)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNothingToVerify, err)
	}

	var chains []Chain
	for _, e := range entries {
		name := e.Name()
		if !strings.EqualFold(filepath.Ext(name), runstore.FileExt) {
			continue
		}
		corridor := strings.TrimSuffix(name, filepath.Ext(name))
		if want := strings.ToUpper(corridor) + runstore.FileExt; name != want {
			return nil, fmt.Errorf("%s: a chain file must be named %s, or the core's reader skips it", name, want)
		}
		if !e.Type().IsRegular() {
			return nil, fmt.Errorf("%s: not a regular file", name)
		}
		chain, err := checkLines(ctx, filepath.Join(dir, name), corridor)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		chains = append(chains, chain)
	}
	if len(chains) == 0 {
		return nil, fmt.Errorf("%w: no %s files in %s", ErrNothingToVerify, runstore.FileExt, dir)
	}

	// Hashes and links are the core's judgement. Open verifies every chain.
	if _, err := runstore.Open(dir); err != nil {
		return nil, err
	}
	return chains, nil
}

// checkLines applies the checks the core's reader does not make.
func checkLines(ctx context.Context, path, corridor string) (Chain, error) {
	chain := Chain{Corridor: corridor}
	f, err := os.Open(path)
	if err != nil {
		return chain, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), maxLine)
	// Split on \n alone: the default also drops \r, which would hide a change
	// to the bytes.
	sc.Split(splitNewline)

	line := 0
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return chain, err
		}
		line++
		at := func() string { return fmt.Sprintf("line %d, after seq %d", line, chain.LastSeq) }

		var r runstore.Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return chain, fmt.Errorf("%s: not a record: %w", at(), err)
		}
		if r.Version < runstore.LegacyVersion || r.Version > runstore.Version {
			return chain, fmt.Errorf("line %d, seq %d: record version %d, this build understands %d to %d",
				line, r.Seq, r.Version, runstore.LegacyVersion, runstore.Version)
		}
		// The core writes each line with json.Marshal. Anything else, such as
		// an added field or a repeated key, is outside the hash and would
		// survive verification unnoticed.
		canonical, err := json.Marshal(&r)
		if err != nil {
			return chain, fmt.Errorf("line %d, seq %d: %w", line, r.Seq, err)
		}
		if !bytes.Equal(canonical, sc.Bytes()) {
			return chain, fmt.Errorf("line %d, seq %d: bytes differ from how the core writes this record", line, r.Seq)
		}
		if r.Corridor != corridor {
			return chain, fmt.Errorf("line %d, seq %d: record belongs to corridor %q", line, r.Seq, r.Corridor)
		}

		if chain.Records == 0 {
			chain.FirstSeq, chain.FirstRecordedAt = r.Seq, r.RecordedAt
		} else {
			if r.Seq != chain.LastSeq+1 {
				return chain, fmt.Errorf("line %d: seq %d follows seq %d", line, r.Seq, chain.LastSeq)
			}
			if r.RecordedAt.Before(chain.LastRecordedAt) {
				chain.EarlierThanPrevious = append(chain.EarlierThanPrevious, r.Seq)
			}
		}
		chain.Records++
		chain.LastSeq, chain.LastRecordedAt, chain.Head = r.Seq, r.RecordedAt, r.Hash
	}
	if err := sc.Err(); err != nil {
		return chain, fmt.Errorf("line %d: %w", line+1, err)
	}
	if chain.Records == 0 {
		return chain, errors.New("holds no records")
	}
	return chain, nil
}

// splitNewline is bufio.ScanLines without the removal of a trailing \r. A last
// line with no newline is still returned, as the core accepts one.
func splitNewline(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}
