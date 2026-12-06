package colf

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pndpti/colf/schema"
)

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

// TestReadDict reads the city column from the bytes TestWriteDict expects:
// city=["Mumbai", "Delhi", "Mumbai", "Mumbai"], dictionary-encoded.
func TestReadDict(t *testing.T) {
	file := bytes.Join([][]byte{
		[]byte("COLF"), {0x01}, // bytes 0-4: magic, version
		{0x02},                               // byte 5: dictCount = 2
		{0x06, 'M', 'u', 'm', 'b', 'a', 'i'}, // dict[0] = "Mumbai"
		{0x05, 'D', 'e', 'l', 'h', 'i'},      // dict[1] = "Delhi"
		{0x00, 0x01, 0x00, 0x00},             // indexes: Mumbai, Delhi, Mumbai, Mumbai
		{0x04, 0x01},                         // numRows=4, numCols=1
		{0x04, 'c', 'i', 't', 'y', 0x01, 0x01, 0x05, 0x12}, // "city", string, dict, offset 5, size 18
		{0x0B, 0x00, 0x00, 0x00},                           // footer length = 11
		[]byte("COLF"),
	}, nil)

	path := filepath.Join(t.TempDir(), "t.colf")
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ReadColumn(path, "city")
	if err != nil {
		t.Fatal(err)
	}
	want := &schema.StringColumn{Values: []string{"Mumbai", "Delhi", "Mumbai", "Mumbai"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
