// Package colf writes and reads colf files. See docs/FORMAT.md.
package colf

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"github.com/pndpti/colf/format"
	"github.com/pndpti/colf/schema"
)

type Encoding uint8

const (
	Plain Encoding = iota
	Dict
)

type colInfo struct {
	offset   int
	size     int
	encoding Encoding
}

func encodePlainStrings(values []string) []byte {
	var b []byte
	for _, s := range values {
		b = binary.AppendUvarint(b, uint64(len(s)))
		b = append(b, s...)
	}
	return b
}

func encodeDictStrings(values []string) []byte {
	index := map[string]int{}
	var dict []string
	idx := make([]int, 0, len(values))

	for _, v := range values {
		i, ok := index[v]
		if !ok {
			i = len(index)
			index[v] = i
			dict = append(dict, v)
		}
		idx = append(idx, i)
	}

	b := binary.AppendUvarint(nil, uint64(len(dict)))
	b = append(b, encodePlainStrings(dict)...)
	for _, i := range idx {
		b = binary.AppendUvarint(b, uint64(i))
	}
	return b
}

func decodeDictStrings(r *format.BufReader, numRows int) []string {
	result := make([]string, 0, numRows)
	dictCount := int(r.Uvarint())
	dict := make([]string, 0, dictCount)
	for range dictCount {
		n := r.Uvarint()
		dict = append(dict, string(r.Bytes(int(n))))
	}

	for range numRows {
		index := r.Uvarint()
		result = append(result, dict[int(index)])
	}
	return result
}

// Write encodes cols (each *schema.Int64Column or *schema.StringColumn,
// in the same order as sc.Fields) as a colf file.
func Write(w io.Writer, sc schema.Schema, cols []any) error {
	// magic + version, columns (record offset/size), footer, footer length, magic
	b := []byte("COLF")
	b = append(b, 1)
	var infos []colInfo
	numRows := 0

	for _, col := range cols {
		offset := len(b)
		enc := Plain
		switch c := col.(type) {
		case *schema.Int64Column:
			numRows = len(c.Values)
			for _, v := range c.Values {
				b = binary.LittleEndian.AppendUint64(b, uint64(v))
			}
		case *schema.StringColumn:
			numRows = len(c.Values)
			plain := encodePlainStrings(c.Values)
			dict := encodeDictStrings(c.Values)
			if len(dict) < len(plain) {
				b = append(b, dict...)
				enc = Dict
			} else {
				b = append(b, plain...)
			}
		}
		infos = append(infos, colInfo{offset: offset, size: len(b) - offset, encoding: enc})
	}

	footerStart := len(b)
	b = binary.AppendUvarint(b, uint64(numRows))
	b = binary.AppendUvarint(b, uint64(len(cols)))
	for i, info := range infos {
		name := sc.Fields[i].Name
		typ := sc.Fields[i].Type
		b = binary.AppendUvarint(b, uint64(len(name)))
		b = append(b, name...)
		b = append(b, byte(typ))
		b = append(b, byte(info.encoding))
		b = binary.AppendUvarint(b, uint64(info.offset))
		b = binary.AppendUvarint(b, uint64(info.size))
	}
	footerLength := len(b) - footerStart
	b = binary.LittleEndian.AppendUint32(b, uint32(footerLength))
	b = append(b, "COLF"...)

	_, err := w.Write(b)
	return err
}

func ReadColumn(file, column string) (any, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fileInfo, err := f.Stat()
	if err != nil {
		return nil, err
	}
	fileSize := fileInfo.Size()
	metadata := make([]byte, 8)
	byts, err := f.ReadAt(metadata, fileSize-8)
	if err != nil {
		return nil, err
	}

	if string(metadata[byts-4:]) != "COLF" {
		err := fmt.Errorf("invalid file format: %q", string(metadata[byts-4:]))
		return nil, err
	}

	footerLen := int64(binary.LittleEndian.Uint32(metadata[:byts-4]))
	footer := make([]byte, footerLen)
	_, err = f.ReadAt(footer, fileSize-footerLen-8)
	if err != nil {
		return nil, err
	}

	r := format.NewBufReader(footer)
	// numRows := int(r.Uvarint())
	var numRows int
	numCols := int(r.Uvarint())
	var sc schema.Schema
	var infos []colInfo
	for range numCols {
		nameLength := int(r.Uvarint())
		name := string(r.Bytes(nameLength))
		typ := schema.Type(r.Bytes(1)[0])
		//	enc := Encoding(r.Bytes(1)[0])
		//	offset := int(r.Uvarint())
		//	size := int(r.Uvarint())

		sc.Fields = append(sc.Fields, schema.Field{Name: name, Type: typ})
		// infos = append(infos, colInfo{offset: offset, size: size, encoding: enc})
	}
	numGroups := int(r.Uvarint())
	for range numGroups {
		rows := int(r.Uvarint())
		numRows += rows
		for range numCols {
			enc := Encoding(r.Bytes(1)[0])
			offset := int(r.Uvarint())
			size := int(r.Uvarint())
			infos = append(infos, colInfo{offset: offset, size: size, encoding: enc})
		}
	}
	if r.Err() != nil {
		return nil, r.Err()
	}

	colIndex := -1
	for i := range sc.Fields {
		if sc.Fields[i].Name == column {
			colIndex = i
			break
		}
	}
	if colIndex == -1 {
		err = fmt.Errorf("column not found: %q", column)
		return nil, err
	}

	colSize := infos[colIndex].size
	colOffset := infos[colIndex].offset
	colData := make([]byte, colSize)
	_, err = f.ReadAt(colData, int64(colOffset))
	if err != nil {
		return nil, err
	}
	cbuf := format.NewBufReader(colData)
	switch sc.Fields[colIndex].Type {
	case schema.Int64:
		c := &schema.Int64Column{}
		for range numRows {
			c.Values = append(c.Values, int64(cbuf.Uint64()))
		}
		if cbuf.Err() != nil {
			return nil, cbuf.Err()
		}
		return c, nil
	case schema.String:
		c := &schema.StringColumn{}
		if infos[colIndex].encoding == Plain {
			for range numRows {
				s := cbuf.Uvarint()
				v := string(cbuf.Bytes(int(s)))
				c.Values = append(c.Values, v)
			}
		} else {
			c.Values = decodeDictStrings(cbuf, numRows)
		}
		if cbuf.Err() != nil {
			return nil, cbuf.Err()
		}

		return c, nil
	}

	return nil, fmt.Errorf("unknown type")
}

func WriteGroups(w io.Writer, sc schema.Schema, cols []any, groupSize int) error {
	if groupSize < 1 {
		return fmt.Errorf("invalid group size: %d", groupSize)
	}

	b := []byte("COLF")
	b = append(b, 1)
	var numRows int
	switch cols[0].(type) {
	case *schema.Int64Column:
		numRows = len(cols[0].(*schema.Int64Column).Values)
	case *schema.StringColumn:
		numRows = len(cols[0].(*schema.StringColumn).Values)
	}

	var groups [][]colInfo
	var groupRows []int
	for start := 0; start < numRows; start += groupSize {
		end := min(numRows, start+groupSize)
		var infos []colInfo
		for _, col := range cols {
			offset := len(b)
			enc := Plain
			switch c := col.(type) {
			case *schema.Int64Column:
				for _, v := range c.Values[start:end] {
					b = binary.LittleEndian.AppendUint64(b, uint64(v))
				}
			case *schema.StringColumn:
				plain := encodePlainStrings(c.Values[start:end])
				dict := encodeDictStrings(c.Values[start:end])
				if len(dict) < len(plain) {
					b = append(b, dict...)
					enc = Dict
				} else {
					b = append(b, plain...)
				}
			}
			infos = append(infos, colInfo{offset: offset, size: len(b) - offset, encoding: enc})
		}
		groups = append(groups, infos)
		groupRows = append(groupRows, end-start)
	}
	footerStart := len(b)
	numCols := len(cols)
	b = binary.AppendUvarint(b, uint64(numCols))
	for i := range sc.Fields {
		b = binary.AppendUvarint(b, uint64(len(sc.Fields[i].Name)))
		b = append(b, sc.Fields[i].Name...)
		b = append(b, byte(sc.Fields[i].Type))
	}
	b = binary.AppendUvarint(b, uint64(len(groups)))
	for i := range groups {
		b = binary.AppendUvarint(b, uint64(groupRows[i]))
		for n := range cols {
			enc := groups[i][n].encoding
			offset := groups[i][n].offset
			size := groups[i][n].size
			b = append(b, byte(enc))
			b = binary.AppendUvarint(b, uint64(offset))
			b = binary.AppendUvarint(b, uint64(size))
		}
	}
	footerLength := len(b) - footerStart
	b = binary.LittleEndian.AppendUint32(b, uint32(footerLength))
	b = append(b, "COLF"...)

	_, err := w.Write(b)
	return err
}
