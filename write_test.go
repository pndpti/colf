package colf

import (
	"bytes"
	"testing"

	"github.com/pndpti/colf/schema"
)

// TestWrite checks the exact bytes for id=[1], name=["a"].
// The layout follows docs/FORMAT.md.
func TestWrite(t *testing.T) {
	sc := schema.Schema{Fields: []schema.Field{
		{Name: "id", Type: schema.Int64},
		{Name: "name", Type: schema.String},
	}}
	cols := []any{
		&schema.Int64Column{Values: []int64{1}},
		&schema.StringColumn{Values: []string{"a"}},
	}

	want := bytes.Join([][]byte{
		[]byte("COLF"), {0x01}, // magic, version
		{0x01, 0, 0, 0, 0, 0, 0, 0},              // id: 1
		{0x01, 'a'},                              // name: len 1, "a"
		{0x01, 0x02},                             // numRows=1, numCols=2
		{0x02, 'i', 'd', 0x00, 0x00, 0x05, 0x08}, // "id", int64, plain, offset 5, size 8
		{0x04, 'n', 'a', 'm', 'e', 0x01, 0x00, 0x0D, 0x02}, // "name", string, plain, offset 13, size 2
		{0x12, 0x00, 0x00, 0x00},                           // footer length = 18
		[]byte("COLF"),
	}, nil)

	var buf bytes.Buffer
	if err := Write(&buf, sc, cols); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if got := buf.Bytes(); !bytes.Equal(got, want) {
		t.Errorf("bytes mismatch\n got: % x\nwant: % x", got, want)
	}
}

// TestWriteDict checks that a string column with repeated values is
// dictionary-encoded, because that is smaller than plain (18 vs 27 bytes).
func TestWriteDict(t *testing.T) {
	sc := schema.Schema{Fields: []schema.Field{
		{Name: "city", Type: schema.String},
	}}
	cols := []any{
		&schema.StringColumn{Values: []string{"Mumbai", "Delhi", "Mumbai", "Mumbai"}},
	}

	want := bytes.Join([][]byte{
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

	var buf bytes.Buffer
	if err := Write(&buf, sc, cols); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if got := buf.Bytes(); !bytes.Equal(got, want) {
		t.Errorf("bytes mismatch\n got: % x\nwant: % x", got, want)
	}
}
