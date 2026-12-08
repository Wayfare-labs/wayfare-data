// Package ingest copies new records from a copy of the core's data into the
// archive. The rule for records is in docs/adr/0002.
package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Wayfare-labs/wayfare-data/internal/archive"
	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

// ErrConflict means the source disagrees with the archive about a record that
// is already archived. Nothing is written; a person has to look.
var ErrConflict = errors.New("source disagrees with the archive")

// Options says where to ingest to and what to stamp on provenance.
type Options struct {
	Archive string
	// Now is when this run saw the records. It comes from the clock, never
	// from a commit.
	Now    time.Time
	RunID  string // empty outside CI
	DryRun bool
}

// Change is what one run adds to one corridor.
type Change struct {
	Corridor string
	FromSeq  int64
	ToSeq    int64
	Added    int
	Resealed int // of Added, those given the archive's own hashes
	Chain    string
	Gap      *archive.GapEntry

	chainLines []byte
	provLines  []byte
}

// Result is the outcome of a run. No Changes means nothing was written.
type Result struct {
	Changes []Change
	// Notes report things worth knowing that did not stop the run.
	Notes []string
}

// Added counts the records across all corridors.
func (r Result) Added() int {
	n := 0
	for _, c := range r.Changes {
		n += c.Added
	}
	return n
}

// Run ingests src. Either every corridor's new records are written or, on any
// error, none are.
func Run(ctx context.Context, src Source, opt Options) (Result, error) {
	var res Result
	if opt.Archive == "" || opt.Now.IsZero() {
		return res, errors.New("ingest: an archive path and a time are required")
	}
	root := filepath.Clean(opt.Archive)

	// Refuse to build on an archive that does not check out.
	existing, err := archive.Load(ctx, root)
	if err != nil {
		return res, fmt.Errorf("the archive is damaged: %w", err)
	}
	if len(existing) > 0 {
		if _, err := archive.Verify(ctx, root); err != nil {
			return res, fmt.Errorf("the archive is damaged: %w", err)
		}
	}

	for _, name := range slices.Sorted(maps.Keys(src.Chains)) {
		records, err := corecheck.ReadChain(ctx, name, src.Chains[name])
		if err != nil {
			return Result{}, fmt.Errorf("source %s does not verify: %w", name, err)
		}
		change, notes, err := plan(name, existing[name], records, src, opt)
		if err != nil {
			return Result{}, err
		}
		res.Notes = append(res.Notes, notes...)
		if change != nil {
			res.Changes = append(res.Changes, *change)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(existing)) {
		if _, ok := src.Chains[name]; !ok {
			res.Notes = append(res.Notes, name+": not in the source; the archived records stay")
		}
	}

	if opt.DryRun || len(res.Changes) == 0 {
		return res, nil
	}
	return res, apply(ctx, root, res.Changes, len(existing) > 0)
}

// plan works out what one corridor gains, without writing anything.
func plan(name string, have *archive.Corridor, source []corecheck.Record, src Source, opt Options) (*Change, []string, error) {
	archived := have.BySeq()
	tip, hasTip := have.Tip()

	var fresh []corecheck.Record
	unarchived := 0
	for _, r := range source {
		old, ok := archived[r.Seq]
		switch {
		case ok:
			same, err := corecheck.SameContent(old, r)
			if err != nil {
				return nil, nil, err
			}
			if !same {
				return nil, nil, fmt.Errorf("%w: %s seq %d has different contents", ErrConflict, name, r.Seq)
			}
		case !hasTip || r.Seq > tip.Seq:
			fresh = append(fresh, r)
		default:
			unarchived++
		}
	}

	var notes []string
	if unarchived > 0 {
		notes = append(notes, fmt.Sprintf(
			"%s: the source has %d record(s) from a range the archive marked missing; not added, because the archive only appends",
			name, unarchived))
	}
	if len(fresh) == 0 {
		if last := source[len(source)-1].Seq; hasTip && last < tip.Seq {
			notes = append(notes, fmt.Sprintf("%s: the source ends at seq %d, behind the archive at seq %d", name, last, tip.Seq))
		}
		return nil, notes, nil
	}

	change := &Change{Corridor: name, FromSeq: fresh[0].Seq, ToSeq: fresh[len(fresh)-1].Seq, Added: len(fresh)}
	seen := opt.Now.UTC().Format(time.RFC3339)
	chains := 0
	if have != nil {
		chains = len(have.Chains)
	}

	expected, prev := int64(1), corecheck.Genesis
	if hasTip {
		expected, prev = tip.Seq+1, tip.Hash
	}
	var prov bytes.Buffer
	if fresh[0].Seq > expected {
		reason := "the core's window had already rotated before the first ingest"
		if hasTip {
			reason = "the core's window began above the archive tip"
		}
		change.Gap = &archive.GapEntry{
			V: 1, Kind: "gap", Corridor: name,
			FromSeq: expected, ToSeq: fresh[0].Seq - 1, DetectedAt: seen, Reason: reason,
		}
		if err := writeLine(&prov, change.Gap); err != nil {
			return nil, nil, err
		}
		chains, prev = chains+1, corecheck.Genesis
	} else if !hasTip {
		chains = 1
	}
	change.Chain = archive.ChainName(chains)

	var runID *string
	if opt.RunID != "" {
		runID = &opt.RunID
	}
	var lines bytes.Buffer
	for _, r := range fresh {
		out := r
		// A record that already follows the archive's tip is kept byte for
		// byte. After the core rotates none will, and each is sealed onto
		// the archive's own chain.
		if r.PrevHash != prev {
			var err error
			if out, err = corecheck.Reseal(r, prev); err != nil {
				return nil, nil, err
			}
			change.Resealed++
		}
		lines.Write(out.Line)
		lines.WriteByte('\n')
		err := writeLine(&prov, archive.RecordEntry{
			V: 1, Kind: "record", Corridor: name, Seq: out.Seq,
			ArchiveHash: out.Hash, CoreHash: r.Hash, IdenticalToCore: out.Hash == r.Hash,
			CoreSHA: src.SHA, CoreRef: src.Ref, FirstSeenAt: seen, IngestRun: runID, Chain: change.Chain,
		})
		if err != nil {
			return nil, nil, err
		}
		prev = out.Hash
	}
	change.chainLines, change.provLines = lines.Bytes(), prov.Bytes()
	return change, notes, nil
}

func writeLine(w *bytes.Buffer, v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.Write(line)
	w.WriteByte('\n')
	return nil
}

// apply builds the new archive beside the old one, checks it, and swaps it in.
func apply(ctx context.Context, root string, changes []Change, hadRecords bool) error {
	parent := filepath.Dir(root)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".ingest-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	next := filepath.Join(work, "next")
	if err := os.Mkdir(next, 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(root); err == nil {
		if err := os.CopyFS(next, os.DirFS(root)); err != nil {
			return err
		}
	}
	for _, c := range changes {
		if err := appendFile(filepath.Join(next, archive.ChainPath(c.Corridor, c.Chain)), c.chainLines); err != nil {
			return err
		}
		if err := appendFile(filepath.Join(next, archive.ProvenancePath(c.Corridor)), c.provLines); err != nil {
			return err
		}
	}
	if err := archive.WriteManifest(ctx, next); err != nil {
		return fmt.Errorf("the new archive does not check out, nothing written: %w", err)
	}
	if _, err := archive.Verify(ctx, next); err != nil {
		return fmt.Errorf("the new archive does not check out, nothing written: %w", err)
	}
	if hadRecords {
		if err := archive.AppendOnly(root, next); err != nil {
			return fmt.Errorf("the new archive does not only append, nothing written: %w", err)
		}
	}

	old := filepath.Join(work, "old")
	if err := os.Rename(root, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(next, root); err != nil {
		return errors.Join(err, os.Rename(old, root))
	}
	return nil
}

func appendFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	return errors.Join(werr, f.Close())
}
