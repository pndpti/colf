package colf

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pndpti/colf/schema"
)

// TestRoundTrip writes a file, then reads each column back with ReadColumn.
// city repeats values, so it is dictionary-encoded; name stays plain.
func TestRoundTrip(t *testing.T) {
	sc := schema.Schema{Fields: []schema.Field{
		{Name: "id", Type: schema.Int64},
		{Name: "name", Type: schema.String},
		{Name: "city", Type: schema.String},
	}}
	cols := []any{
		&schema.Int64Column{Values: []int64{1, 2, 3}},
		&schema.StringColumn{Values: []string{"a", "bb", "ccc"}},
		&schema.StringColumn{Values: []string{"Mumbai", "Mumbai", "Mumbai"}},
	}

	path := filepath.Join(t.TempDir(), "t.colf")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(f, sc, cols); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	for i, field := range sc.Fields {
		got, err := ReadColumn(path, field.Name)
		if err != nil {
			t.Fatalf("%s: %v", field.Name, err)
		}
		if !reflect.DeepEqual(got, cols[i]) {
			t.Errorf("%s = %+v, want %+v", field.Name, got, cols[i])
		}
	}
}
