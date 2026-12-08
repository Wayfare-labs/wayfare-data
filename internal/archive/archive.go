// Package archive reads, writes and checks the archive directory:
//
//	<root>/<CORRIDOR>/chain-0001/<CORRIDOR>.ndjson
//	<root>/PROVENANCE/<CORRIDOR>.ndjson
//	<root>/MANIFEST.json
//
// The format is described in docs/archive-format.md. Nothing in here hashes a
// record; that is corecheck's job.
package archive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

const (
	manifestName  = "MANIFEST.json"
	provenanceDir = "PROVENANCE"
	chainExt      = ".ndjson"
)

// RecordEntry says where one archived record came from.
type RecordEntry struct {
	V               int     `json:"v"`
	Kind            string  `json:"kind"` // "record"
	Corridor        string  `json:"corridor"`
	Seq             int64   `json:"seq"`
	ArchiveHash     string  `json:"archive_hash"`
	CoreHash        string  `json:"core_hash"`
	IdenticalToCore bool    `json:"identical_to_core"`
	CoreSHA         *string `json:"core_sha"` // null when the source was not a commit
	CoreRef         string  `json:"core_ref"`
	FirstSeenAt     string  `json:"first_seen_at"`
	IngestRun       *string `json:"ingest_run"` // null outside a CI run
	Chain           string  `json:"chain"`
}

// GapEntry says which sequence numbers the archive does not have. The records
// are never filled in.
type GapEntry struct {
	V          int    `json:"v"`
	Kind       string `json:"kind"` // "gap"
	Corridor   string `json:"corridor"`
	FromSeq    int64  `json:"from_seq"`
	ToSeq      int64  `json:"to_seq"`
	DetectedAt string `json:"detected_at"`
	Reason     string `json:"reason"`
}

// Chain is one chain directory of a corridor.
type Chain struct {
	Name    string // chain-0001
	Records []corecheck.Record
}

// Corridor is everything the archive holds for one corridor.
type Corridor struct {
	Name    string
	Chains  []Chain
	Entries []RecordEntry
	Gaps    []GapEntry
}

// Tip returns the newest archived record, or false if there is none.
func (c *Corridor) Tip() (corecheck.Record, bool) {
	if c == nil || len(c.Chains) == 0 {
		return corecheck.Record{}, false
	}
	last := c.Chains[len(c.Chains)-1]
	return last.Records[len(last.Records)-1], true
}

// BySeq indexes the archived records.
func (c *Corridor) BySeq() map[int64]corecheck.Record {
	out := map[int64]corecheck.Record{}
	if c != nil {
		for _, ch := range c.Chains {
			for _, r := range ch.Records {
				out[r.Seq] = r
			}
		}
	}
	return out
}

// ChainPath is where a corridor's chain file lives, relative to the root.
func ChainPath(corridor, chain string) string {
	return filepath.Join(corridor, chain, corridor+chainExt)
}

// ProvenancePath is where a corridor's provenance lives, relative to the root.
func ProvenancePath(corridor string) string {
	return filepath.Join(provenanceDir, corridor+chainExt)
}

// ChainName formats the n-th chain directory name, counting from 1.
func ChainName(n int) string { return fmt.Sprintf("chain-%04d", n) }

var chainDirName = regexp.MustCompile(`^chain-[0-9]{4}$`)

// files lists every file under root except the manifest, as slash-separated
// relative paths. Anything that is not a regular file or directory is refused.
func files(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: not a regular file", rel)
		}
		if rel != manifestName {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out, err
}

// Load reads an archive and checks that its chains verify and that provenance
// accounts for every record and every missing sequence number. A root that
// does not exist, or is empty, gives no corridors and no error.
func Load(ctx context.Context, root string) (map[string]*Corridor, error) {
	if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
		return map[string]*Corridor{}, nil
	} else if err != nil {
		return nil, err
	}
	paths, err := files(root)
	if err != nil {
		return nil, err
	}

	out := map[string]*Corridor{}
	get := func(name string) *Corridor {
		if out[name] == nil {
			out[name] = &Corridor{Name: name}
		}
		return out[name]
	}
	// Sorted order visits chain-0001 before chain-0002.
	for _, rel := range paths {
		parts := strings.Split(rel, "/")
		name := strings.TrimSuffix(parts[len(parts)-1], chainExt)
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		// Appending to a file that does not end in a newline would join two
		// lines.
		if !bytes.HasSuffix(data, []byte("\n")) {
			return nil, fmt.Errorf("%s: does not end with a newline", rel)
		}
		switch {
		case !strings.HasSuffix(rel, chainExt) || !corecheck.ValidCorridor(name):
			return nil, fmt.Errorf("%s: not part of the archive layout", rel)
		case len(parts) == 2 && parts[0] == provenanceDir:
			if err := get(name).readProvenance(data); err != nil {
				return nil, fmt.Errorf("%s: %w", rel, err)
			}
		case len(parts) == 3 && parts[0] == name && chainDirName.MatchString(parts[1]):
			c := get(name)
			if want := ChainName(len(c.Chains) + 1); parts[1] != want {
				return nil, fmt.Errorf("%s: expected %s next", rel, want)
			}
			records, err := corecheck.ReadChain(ctx, name, data)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", rel, err)
			}
			c.Chains = append(c.Chains, Chain{Name: parts[1], Records: records})
		default:
			return nil, fmt.Errorf("%s: not part of the archive layout", rel)
		}
	}
	for _, c := range out {
		if err := c.reconcile(); err != nil {
			return nil, fmt.Errorf("%s: %w", c.Name, err)
		}
	}
	return out, nil
}

func strict(line []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("more than one value on the line")
	}
	return nil
}

func (c *Corridor) readProvenance(data []byte) error {
	for i, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		var head struct {
			V        int    `json:"v"`
			Kind     string `json:"kind"`
			Corridor string `json:"corridor"`
		}
		if err := json.Unmarshal(line, &head); err != nil {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
		if head.V != 1 || head.Corridor != c.Name {
			return fmt.Errorf("line %d: version %d for corridor %q", i+1, head.V, head.Corridor)
		}
		var err error
		switch head.Kind {
		case "record":
			var e RecordEntry
			err = strict(line, &e)
			c.Entries = append(c.Entries, e)
		case "gap":
			var g GapEntry
			err = strict(line, &g)
			c.Gaps = append(c.Gaps, g)
		default:
			err = fmt.Errorf("unknown kind %q", head.Kind)
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	return nil
}

// reconcile holds the chains and provenance to each other.
func (c *Corridor) reconcile() error {
	i := 0
	next := int64(1)
	gaps := c.Gaps
	for _, chain := range c.Chains {
		for _, r := range chain.Records {
			// Every number skipped must be declared, exactly.
			if r.Seq != next {
				if len(gaps) == 0 || gaps[0].FromSeq != next || gaps[0].ToSeq != r.Seq-1 || r.Seq < next {
					return fmt.Errorf("seq %d follows seq %d without a matching gap entry", r.Seq, next-1)
				}
				gaps = gaps[1:]
			}
			next = r.Seq + 1

			if i >= len(c.Entries) {
				return fmt.Errorf("seq %d has no provenance entry", r.Seq)
			}
			e := c.Entries[i]
			i++
			switch {
			case e.Seq != r.Seq || e.Chain != chain.Name || e.ArchiveHash != r.Hash:
				return fmt.Errorf("provenance for seq %d does not match record seq %d in %s", e.Seq, r.Seq, chain.Name)
			case e.IdenticalToCore != (e.CoreHash == e.ArchiveHash):
				return fmt.Errorf("provenance for seq %d contradicts itself on identical_to_core", e.Seq)
			}
			if _, err := time.Parse(time.RFC3339, e.FirstSeenAt); err != nil {
				return fmt.Errorf("provenance for seq %d: first_seen_at: %w", e.Seq, err)
			}
		}
	}
	if i != len(c.Entries) {
		return fmt.Errorf("provenance lists %d records, the chains hold %d: records are missing", len(c.Entries), i)
	}
	if len(gaps) != 0 {
		return fmt.Errorf("gap entry %d to %d matches no break in the chains", gaps[0].FromSeq, gaps[0].ToSeq)
	}
	return nil
}
