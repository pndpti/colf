package colf

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pndpti/colf/schema"
)

// TestRead decodes the same bytes TestWrite expects: id=[1], name=["a"].
func TestRead(t *testing.T) {
	file := bytes.Join([][]byte{
		[]byte("COLF"), {0x01}, // magic, version
		{0x01, 0, 0, 0, 0, 0, 0, 0},              // id: 1
		{0x01, 'a'},                              // name: len 1, "a"
		{0x01, 0x02},                             // numRows=1, numCols=2
		{0x02, 'i', 'd', 0x00, 0x00, 0x05, 0x08}, // "id", int64, plain, offset 5, size 8
		{0x04, 'n', 'a', 'm', 'e', 0x01, 0x00, 0x0D, 0x02}, // "name", string, plain, offset 13, size 2
		{0x12, 0x00, 0x00, 0x00},                           // footer length = 18
		[]byte("COLF"),
	}, nil)

	wantSc := schema.Schema{Fields: []schema.Field{
		{Name: "id", Type: schema.Int64},
		{Name: "name", Type: schema.String},
	}}
	wantCols := []any{
		&schema.Int64Column{Values: []int64{1}},
		&schema.StringColumn{Values: []string{"a"}},
	}

	sc, cols, err := Read(file)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !reflect.DeepEqual(sc, wantSc) {
		t.Errorf("schema = %+v, want %+v", sc, wantSc)
	}
	if !reflect.DeepEqual(cols, wantCols) {
		t.Errorf("cols = %+v, want %+v", cols, wantCols)
	}
}

// TestReadColumn reads only the id column from id=[1, 2], name=["a", "bb"].
func TestReadColumn(t *testing.T) {
	file := bytes.Join([][]byte{
		[]byte("COLF"), {0x01}, // bytes 0-4:   magic, version
		{0x01, 0, 0, 0, 0, 0, 0, 0},              // bytes 5-12:  id: 1
		{0x02, 0, 0, 0, 0, 0, 0, 0},              // bytes 13-20: id: 2
		{0x01, 'a'},                              // bytes 21-22: name: len 1, "a"
		{0x02, 'b', 'b'},                         // bytes 23-25: name: len 2, "bb"
		{0x02, 0x02},                             // bytes 26-27: numRows=2, numCols=2
		{0x02, 'i', 'd', 0x00, 0x00, 0x05, 0x10}, // "id", int64, plain, offset 5, size 16
		{0x04, 'n', 'a', 'm', 'e', 0x01, 0x00, 0x15, 0x05}, // "name", string, plain, offset 21, size 5
		{0x12, 0x00, 0x00, 0x00},                           // footer length = 18
		[]byte("COLF"),
	}, nil)

	path := filepath.Join(t.TempDir(), "t.colf")
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ReadColumn(path, "name")
	if err != nil {
		t.Fatal(err)
	}
	want := &schema.StringColumn{Values: []string{"a", "bb"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
