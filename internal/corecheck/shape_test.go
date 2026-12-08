package corecheck_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Wayfare-labs/wayfare/runstore"

	"github.com/Wayfare-labs/wayfare-data/internal/corecheck"
)

const shapeFile = "core-shape/TEST-SHAPE.ndjson"

// fill sets every exported field under v to a fixed non-zero value, so that no
// field is left out of the encoding by omitempty. A type that contains itself
// is nested once.
func fill(t *testing.T, v reflect.Value, depth map[reflect.Type]int) {
	t.Helper()
	switch v.Kind() {
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(t, v.Elem(), depth)
	case reflect.Slice:
		if depth[v.Type().Elem()] >= 2 {
			return
		}
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(t, v.Index(0), depth)
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			v.Set(reflect.ValueOf(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
			return
		}
		depth[v.Type()]++
		defer func() { depth[v.Type()]-- }()
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				fill(t, v.Field(i), depth)
			}
		}
	default:
		// A map, float or interface in a record would need a decision here.
		t.Fatalf("the core's record now has a %s field; extend fill", v.Kind())
	}
}

// fullRecord is one invented record using every field the core can store.
func fullRecord(t *testing.T) []byte {
	t.Helper()
	var r runstore.Record
	fill(t, reflect.ValueOf(&r).Elem(), map[reflect.Type]int{})
	r.Version, r.Corridor, r.PrevHash = runstore.Version, "TEST-SHAPE", corecheck.Genesis
	// A correction must point at an earlier seq, so the chain starts at 2, as
	// a rotated one would.
	r.Seq, r.Correction.TargetSeq = 2, 1
	if err := r.Seal(); err != nil {
		t.Fatal(err)
	}
	line, err := json.Marshal(&r)
	if err != nil {
		t.Fatal(err)
	}
	return append(line, '\n')
}

func TestFullRecordFixtureVerifies(t *testing.T) {
	chains, err := corecheck.Inspect(context.Background(), filepath.Join(testdata, filepath.Dir(shapeFile)))
	if err != nil {
		t.Fatal(err)
	}
	if len(chains) != 1 || chains[0].Records != 1 {
		t.Fatalf("%+v", chains)
	}
}
