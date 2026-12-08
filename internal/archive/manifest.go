package archive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

// Manifest lists every file in the archive. It holds nothing that cannot be
// recomputed from those files and the core pin, so the same archive always
// gives the same manifest.
type Manifest struct {
	Schema      int            `json:"schema"`
	GeneratedBy string         `json:"generated_by"`
	CorePin     string         `json:"core_pin"`
	Files       []ManifestFile `json:"files"`
}

// ManifestFile describes one file. The record fields are set for chain files.
type ManifestFile struct {
	Path            string `json:"path"`
	SHA256          string `json:"sha256"` // of the file's bytes, not a record hash
	Records         int    `json:"records,omitempty"`
	FirstSeq        int64  `json:"first_seq,omitempty"`
	LastSeq         int64  `json:"last_seq,omitempty"`
	FirstRecordedAt string `json:"first_recorded_at,omitempty"`
	LastRecordedAt  string `json:"last_recorded_at,omitempty"`
}

// Build computes the manifest of the archive at root, loading and checking it.
func Build(ctx context.Context, root string) (Manifest, error) {
	m := Manifest{Schema: 1, GeneratedBy: "wfdata", CorePin: corecheck.CorePin}
	corridors, err := Load(ctx, root)
	if err != nil {
		return m, err
	}
	paths, err := files(root)
	if err != nil {
		return m, err
	}
	for _, rel := range paths {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return m, err
		}
		sum := sha256.Sum256(data)
		f := ManifestFile{Path: "archive/" + rel, SHA256: hex.EncodeToString(sum[:])}
		if parts := strings.Split(rel, "/"); len(parts) == 3 {
			for _, chain := range corridors[parts[0]].Chains {
				if chain.Name != parts[1] {
					continue
				}
				first, last := chain.Records[0], chain.Records[len(chain.Records)-1]
				f.Records, f.FirstSeq, f.LastSeq = len(chain.Records), first.Seq, last.Seq
				f.FirstRecordedAt = first.RecordedAt.Format(time.RFC3339)
				f.LastRecordedAt = last.RecordedAt.Format(time.RFC3339)
			}
		}
		m.Files = append(m.Files, f)
	}
	return m, nil
}

func (m Manifest) encode() ([]byte, error) {
	data, err := json.MarshalIndent(m, "", "  ")
	return append(data, '\n'), err
}

// WriteManifest rebuilds and writes root's manifest.
func WriteManifest(ctx context.Context, root string) error {
	m, err := Build(ctx, root)
	if err != nil {
		return err
	}
	data, err := m.encode()
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, manifestName), data, 0o644)
}

// Verify checks the whole archive and that the manifest describes it exactly.
// An archive with no records returns corecheck.ErrNothingToVerify.
func Verify(ctx context.Context, root string) (Manifest, error) {
	if _, err := os.Stat(root); err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", corecheck.ErrNothingToVerify, err)
	}
	want, err := Build(ctx, root)
	if err != nil {
		return want, err
	}
	have, err := os.ReadFile(filepath.Join(root, manifestName))
	if len(want.Files) == 0 && errors.Is(err, os.ErrNotExist) {
		return want, fmt.Errorf("%w: %s holds no records", corecheck.ErrNothingToVerify, root)
	}
	if err != nil {
		return want, err
	}
	data, err := want.encode()
	if err != nil {
		return want, err
	}
	if !bytes.Equal(have, data) {
		return want, fmt.Errorf("%s does not describe the files in the archive", manifestName)
	}
	if len(want.Files) == 0 {
		return want, fmt.Errorf("%w: %s holds no records", corecheck.ErrNothingToVerify, root)
	}
	return want, nil
}

// AppendOnly checks that current only adds to previous: every file previous
// had is still there and still begins with the same bytes. This is what
// catches a chain that was shortened, or rewritten and resealed, since both
// verify on their own.
func AppendOnly(previous, current string) error {
	old, err := files(previous)
	if err != nil {
		return fmt.Errorf("%w: %w", corecheck.ErrNothingToVerify, err)
	}
	if len(old) == 0 {
		return fmt.Errorf("%w: %s holds no files to compare with", corecheck.ErrNothingToVerify, previous)
	}
	for _, rel := range old {
		before, err := os.ReadFile(filepath.Join(previous, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		after, err := os.ReadFile(filepath.Join(current, filepath.FromSlash(rel)))
		if err != nil {
			return fmt.Errorf("%s was removed: %w", rel, err)
		}
		if !bytes.HasPrefix(after, before) {
			return fmt.Errorf("%s no longer begins with its earlier contents", rel)
		}
	}
	return nil
}
