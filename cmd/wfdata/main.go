// Command wfdata checks copies of Wayfare run stores and keeps an archive of
// them.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

const (
	exitOK     = 0
	exitFailed = 1 // a chain did not verify
	// exitUnknown means no answer was reached: bad usage, or nothing there.
	exitUnknown = 2
)

const usage = `usage:
  wfdata verify DIR...
      Verify every chain file in each DIR. Subdirectories are not searched.
  wfdata verify-archive [-previous DIR] ARCHIVE
      Verify a whole archive; with -previous, also that it only adds to DIR.
  wfdata ingest -archive DIR (-source DIR | -git REPO [-ref REF]...) [-dry-run]
      Add new records to an archive.

Exit status: 0 success, 1 a check failed, 2 nothing could be checked.
`

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "verify-archive":
			return runVerifyArchive(ctx, args[1:], stdout, stderr)
		case "ingest":
			return runIngest(ctx, args[1:], stdout, stderr)
		}
	}
	if len(args) < 2 || args[0] != "verify" {
		fmt.Fprint(stderr, usage)
		return exitUnknown
	}
	code := exitOK
	for _, dir := range args[1:] {
		chains, err := corecheck.Inspect(ctx, dir)
		switch {
		case errors.Is(err, corecheck.ErrNothingToVerify):
			fmt.Fprintf(stderr, "unknown %s: %v\n", dir, err)
			if code == exitOK {
				code = exitUnknown
			}
		case err != nil:
			fmt.Fprintf(stderr, "FAIL %s: %v\n", dir, err)
			code = exitFailed
		default:
			for _, c := range chains {
				report(stdout, c)
			}
		}
	}
	return code
}

func report(w io.Writer, c corecheck.Chain) {
	fmt.Fprintf(w, "ok   %s records=%d seq=%d..%d latest=%s head=%s\n",
		c.Corridor, c.Records, c.FirstSeq, c.LastSeq, c.LastRecordedAt.UTC().Format(time.RFC3339), c.Head)
	for _, seq := range c.EarlierThanPrevious {
		fmt.Fprintf(w, "note %s seq %d is stamped earlier than the record before it\n", c.Corridor, seq)
	}
}
