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
		{0x01, 0, 0, 0, 0, 0, 0, 0},      // id: 1
		{0x01, 'a'},                      // name: len 1, "a"
		{0x02},                           // numCols = 2
		{0x02, 'i', 'd', 0x00},           // "id", int64
		{0x04, 'n', 'a', 'm', 'e', 0x01}, // "name", string
		{0x01},                           // numGroups = 1
		{0x01},                           // group 0: numRows = 1
		{0x00, 0x05, 0x08},               //   id:   plain, offset 5, size 8
		{0x00, 0x0D, 0x02},               //   name: plain, offset 13, size 2
		{0x13, 0x00, 0x00, 0x00},         // footer length = 19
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
		{0x01},                               // numCols = 1
		{0x04, 'c', 'i', 't', 'y', 0x01},     // "city", string
		{0x01},                               // numGroups = 1
		{0x04},                               // group 0: numRows = 4
		{0x01, 0x05, 0x12},                   //   city: dict, offset 5, size 18
		{0x0C, 0x00, 0x00, 0x00},             // footer length = 12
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

// TestWriteRowGroups checks id=[1, 2], name=["a", "bb"] split into
// row groups of 1 row each. Each group holds its own chunk of every column.
// Footer: column names and types once, then per group: numRows and
// per column chunk: encoding, offset, size.
func TestWriteRowGroups(t *testing.T) {
	sc := schema.Schema{Fields: []schema.Field{
		{Name: "id", Type: schema.Int64},
		{Name: "name", Type: schema.String},
	}}
	cols := []any{
		&schema.Int64Column{Values: []int64{1, 2}},
		&schema.StringColumn{Values: []string{"a", "bb"}},
	}

	want := bytes.Join([][]byte{
		[]byte("COLF"), {0x01}, // bytes 0-4: magic, version
		// group 0
		{0x01, 0, 0, 0, 0, 0, 0, 0}, // bytes 5-12:  id: 1
		{0x01, 'a'},                 // bytes 13-14: name: "a"
		// group 1
		{0x02, 0, 0, 0, 0, 0, 0, 0}, // bytes 15-22: id: 2
		{0x02, 'b', 'b'},            // bytes 23-25: name: "bb"
		// footer: schema
		{0x02},                           // numCols = 2
		{0x02, 'i', 'd', 0x00},           // "id", int64
		{0x04, 'n', 'a', 'm', 'e', 0x01}, // "name", string
		// footer: row groups
		{0x02},                   // numGroups = 2
		{0x01},                   // group 0: numRows = 1
		{0x00, 0x05, 0x08},       //   id:   plain, offset 5, size 8
		{0x00, 0x0D, 0x02},       //   name: plain, offset 13, size 2
		{0x01},                   // group 1: numRows = 1
		{0x00, 0x0F, 0x08},       //   id:   plain, offset 15, size 8
		{0x00, 0x17, 0x03},       //   name: plain, offset 23, size 3
		{0x1A, 0x00, 0x00, 0x00}, // footer length = 26
		[]byte("COLF"),
	}, nil)

	var buf bytes.Buffer
	if err := WriteGroups(&buf, sc, cols, 1); err != nil {
		t.Fatalf("WriteGroups: %v", err)
	}
	if got := buf.Bytes(); !bytes.Equal(got, want) {
		t.Errorf("bytes mismatch\n got: % x\nwant: % x", got, want)
	}
}
