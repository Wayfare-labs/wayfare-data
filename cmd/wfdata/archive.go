package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Wayfare-labs/wayfare-data/internal/archive"
	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
	"github.com/Wayfare-labs/wayfare-data/internal/ingest"
)

// The refs of a fresh clone of the core, in the order they are tried.
var defaultRefs = []string{"refs/remotes/origin/automation/measure", "refs/remotes/origin/main"}

type refList []string

func (r *refList) String() string     { return strings.Join(*r, ",") }
func (r *refList) Set(v string) error { *r = append(*r, v); return nil }

func exitFor(stderr io.Writer, err error) int {
	if errors.Is(err, corecheck.ErrNothingToVerify) {
		fmt.Fprintf(stderr, "unknown: %v\n", err)
		return exitUnknown
	}
	fmt.Fprintf(stderr, "FAIL %v\n", err)
	return exitFailed
}

func runVerifyArchive(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("verify-archive", flag.ContinueOnError)
	flags.SetOutput(stderr)
	previous := flags.String("previous", "", "an earlier copy of the archive that this one may only add to")
	if flags.Parse(args) != nil || flags.NArg() != 1 {
		fmt.Fprint(stderr, usage)
		return exitUnknown
	}
	m, err := archive.Verify(ctx, flags.Arg(0))
	if err != nil {
		return exitFor(stderr, err)
	}
	if *previous != "" {
		if err := archive.AppendOnly(*previous, flags.Arg(0)); err != nil {
			return exitFor(stderr, err)
		}
	}
	for _, f := range m.Files {
		if f.Records > 0 {
			fmt.Fprintf(stdout, "ok   %s records=%d seq=%d..%d latest=%s\n",
				f.Path, f.Records, f.FirstSeq, f.LastSeq, f.LastRecordedAt)
		}
	}
	if *previous != "" {
		fmt.Fprintf(stdout, "ok   only adds to %s\n", *previous)
	}
	return exitOK
}

func runIngest(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("ingest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	target := flags.String("archive", "", "archive directory to add to")
	dir := flags.String("source", "", "directory of chain files to read")
	repo := flags.String("git", "", "clone of the core to read data/ from")
	var refs refList
	flags.Var(&refs, "ref", "ref to read with -git; repeat to give fallbacks")
	dry := flags.Bool("dry-run", false, "report what would be added and write nothing")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *target == "" || (*dir == "") == (*repo == "") {
		fmt.Fprint(stderr, usage)
		return exitUnknown
	}

	var src ingest.Source
	var err error
	if *dir != "" {
		src, err = ingest.FromDir(*dir)
	} else {
		if len(refs) == 0 {
			refs = defaultRefs
		}
		src, err = ingest.FromGit(ctx, *repo, refs)
	}
	if err != nil {
		return exitFor(stderr, err)
	}
	res, err := ingest.Run(ctx, src, ingest.Options{
		Archive: *target, Now: time.Now(), RunID: os.Getenv("GITHUB_RUN_ID"), DryRun: *dry,
	})
	if err != nil {
		return exitFor(stderr, err)
	}
	summarise(stdout, src, res, *dry)
	return exitOK
}

// summarise prints a subject line and body that serve as the commit message
// for what was added.
func summarise(w io.Writer, src ingest.Source, res ingest.Result, dry bool) {
	from := src.Ref
	if src.SHA != nil {
		from = (*src.SHA)[:7]
	}
	prefix := "ingest"
	if dry {
		prefix = "dry run, nothing written"
	}
	fmt.Fprintf(w, "%s: %d record(s) from %s\n", prefix, res.Added(), from)
	for _, c := range res.Changes {
		fmt.Fprintf(w, "%s seq %d..%d into %s, %d resealed\n", c.Corridor, c.FromSeq, c.ToSeq, c.Chain, c.Resealed)
		if c.Gap != nil {
			fmt.Fprintf(w, "%s seq %d..%d MISSING: %s\n", c.Corridor, c.Gap.FromSeq, c.Gap.ToSeq, c.Gap.Reason)
		}
	}
	for _, note := range res.Notes {
		fmt.Fprintf(w, "note %s\n", note)
	}
}
