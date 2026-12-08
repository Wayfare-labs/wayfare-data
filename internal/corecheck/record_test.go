package corecheck_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

func readFixtureChain(t *testing.T) []corecheck.Record {
	t.Helper()
	data, err := os.ReadFile(writeChain(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	records, err := corecheck.ReadChain(context.Background(), "TEST-FIXTURE", data)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

// The archive's whole rule after rotation rests on this: sealing a stored
// record onto the same predecessor gives back the same bytes.
func TestResealReproducesTheCoresBytes(t *testing.T) {
	for _, r := range readFixtureChain(t) {
		again, err := corecheck.Reseal(r, r.PrevHash)
		if err != nil {
			t.Fatal(err)
		}
		if again.Hash != r.Hash || string(again.Line) != string(r.Line) {
			t.Fatalf("seq %d: resealing changed the record", r.Seq)
		}
	}
}

func TestResealOnAnotherPredecessorKeepsTheMeasurement(t *testing.T) {
	r := readFixtureChain(t)[1]
	moved, err := corecheck.Reseal(r, corecheck.Genesis)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Hash == r.Hash || moved.PrevHash != corecheck.Genesis {
		t.Fatalf("not relinked: %+v", moved)
	}
	same, err := corecheck.SameContent(r, moved)
	if err != nil || !same {
		t.Fatalf("same=%v err=%v", same, err)
	}
	moved.Line = []byte(strings.Replace(string(moved.Line), `"floor_loss_pct":"1.00"`, `"floor_loss_pct":"2.00"`, 1))
	if same, err := corecheck.SameContent(r, moved); err != nil || same {
		t.Fatalf("a changed figure compared equal: same=%v err=%v", same, err)
	}
}

func TestReadChainRefusesUnsafeCorridorNames(t *testing.T) {
	for _, name := range []string{"", "..", "../X-Y", "A/B-C", "a-b", "PROVENANCE", "A-B-C", "X-Y\x00"} {
		if _, err := corecheck.ReadChain(context.Background(), name, []byte("{}\n")); err == nil ||
			!strings.Contains(err.Error(), "not a corridor name") {
			t.Errorf("%q: got %v", name, err)
		}
	}
}

func TestCorePinMatchesGoMod(t *testing.T) {
	data, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	want := "github.com/Wayfare-labs/wayfare " + corecheck.CorePin + "\n"
	if !strings.Contains(string(data), want) {
		t.Fatalf("go.mod does not require %s", want)
	}
}
