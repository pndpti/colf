package colf

import (
	"bytes"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/pndpti/colf/schema"
)

// TestReadColumn reads only the id column from id=[1, 2], name=["a", "bb"].
func TestReadColumn(t *testing.T) {
	file := bytes.Join([][]byte{
		[]byte("COLF"), {0x01}, // bytes 0-4:   magic, version
		{0x01, 0, 0, 0, 0, 0, 0, 0},      // bytes 5-12:  id: 1
		{0x02, 0, 0, 0, 0, 0, 0, 0},      // bytes 13-20: id: 2
		{0x01, 'a'},                      // bytes 21-22: name: len 1, "a"
		{0x02, 'b', 'b'},                 // bytes 23-25: name: len 2, "bb"
		{0x02},                           // numCols = 2
		{0x02, 'i', 'd', 0x00},           // "id", int64
		{0x04, 'n', 'a', 'm', 'e', 0x01}, // "name", string
		{0x01},                           // numGroups = 1
		{0x02},                           // group 0: numRows = 2
		{0x00, 0x05, 0x10},               //   id:   plain, offset 5, size 16
		{0x00, 0x15, 0x05},               //   name: plain, offset 21, size 5
		{0x13, 0x00, 0x00, 0x00},         // footer length = 19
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
		{0x01},                               // numCols = 1
		{0x04, 'c', 'i', 't', 'y', 0x01},     // "city", string
		{0x01},                               // numGroups = 1
		{0x04},                               // group 0: numRows = 4
		{0x01, 0x05, 0x12},                   //   city: dict, offset 5, size 18
		{0x0C, 0x00, 0x00, 0x00},             // footer length = 12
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

// TestReadRowGroups reads the bytes TestWriteRowGroups expects:
// id=[1, 2], name=["a", "bb"] in 2 row groups of 1 row each.
// ReadColumn must read the column's chunk from every group and join them.
func TestReadRowGroups(t *testing.T) {
	file := bytes.Join([][]byte{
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

	path := filepath.Join(t.TempDir(), "t.colf")
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		column string
		want   any
	}{
		{"id", &schema.Int64Column{Values: []int64{1, 2}}},
		{"name", &schema.StringColumn{Values: []string{"a", "bb"}}},
	}
	for _, tt := range tests {
		got, err := ReadColumn(path, tt.column)
		if err != nil {
			t.Fatalf("%s: %v", tt.column, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s = %+v, want %+v", tt.column, got, tt.want)
		}
	}
}

func BenchmarkReadCSVColumn(b *testing.B) {
	for b.Loop() {
		file, err := os.Open("sales_1m.csv")
		if err != nil {
			b.Fatal(err)
		}
		r := csv.NewReader(file)
		header, err := r.Read()
		if err != nil {
			b.Fatal(err)
		}
		colIndex := -1
		for i, name := range header {
			if name == "order_id" {
				colIndex = i
				break
			}
		}
		if colIndex == -1 {
			b.Fatal("order_id column not found")
		}
		var data []int64
		for {
			record, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				b.Fatal(err)
			}
			val, err := strconv.ParseInt(record[colIndex], 10, 64)
			if err != nil {
				b.Fatal(err)
			}
			data = append(data, val)
		}
		file.Close()
	}
}

func BenchmarkColfReadColumn(b *testing.B) {
	for b.Loop() {
		_, err := ReadColumn("sales.colf", "order_id")
		if err != nil {
			b.Fatal(err)
		}
	}
}
