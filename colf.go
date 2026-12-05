// Package colf writes and reads colf files. See docs/FORMAT.md.
package colf

import (
	"encoding/binary"
	"errors"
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

// Read decodes a whole colf file.
func Read(b []byte) (schema.Schema, []any, error) {
	var sc schema.Schema
	var infos []colInfo

	// check magic at both ends, read footer length, parse footer, decode each column
	if len(b) < 13 || string(b[:4]) != "COLF" || string(b[len(b)-4:]) != "COLF" {
		return sc, nil, errors.New("not a colf file")
	}

	footerLength := int(binary.LittleEndian.Uint32(b[len(b)-8 : len(b)-4]))
	footerStart := len(b) - 8 - footerLength
	footer := b[footerStart : footerStart+footerLength]

	r := format.NewBufReader(footer)
	numRows := int(r.Uvarint())
	numCols := int(r.Uvarint())

	for range numCols {
		nameLength := int(r.Uvarint())
		name := string(r.Bytes(nameLength))
		typ := schema.Type(r.Bytes(1)[0])
		enc := Encoding(r.Bytes(1)[0])
		offset := int(r.Uvarint())
		size := int(r.Uvarint())

		sc.Fields = append(sc.Fields, schema.Field{Name: name, Type: typ})
		infos = append(infos, colInfo{offset: offset, size: size, encoding: enc})
	}
	if r.Err() != nil {
		return sc, nil, r.Err()
	}

	var cols []any
	for i, info := range infos {
		cr := format.NewBufReader(b[info.offset : info.offset+info.size])

		switch sc.Fields[i].Type {
		case schema.Int64:
			c := &schema.Int64Column{}
			for range numRows {
				c.Values = append(c.Values, int64(cr.Uint64()))
			}
			cols = append(cols, c)
		case schema.String:
			c := &schema.StringColumn{}
			for range numRows {
				n := int(cr.Uvarint())
				s := string(cr.Bytes(n))
				c.Values = append(c.Values, s)
			}
			cols = append(cols, c)
		}
		if cr.Err() != nil {
			return sc, nil, cr.Err()
		}
	}

	return sc, cols, nil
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
	numRows := int(r.Uvarint())
	numCols := int(r.Uvarint())
	var sc schema.Schema
	var infos []colInfo
	for range numCols {
		nameLength := int(r.Uvarint())
		name := string(r.Bytes(nameLength))
		typ := schema.Type(r.Bytes(1)[0])
		enc := Encoding(r.Bytes(1)[0])
		offset := int(r.Uvarint())
		size := int(r.Uvarint())

		sc.Fields = append(sc.Fields, schema.Field{Name: name, Type: typ})
		infos = append(infos, colInfo{offset: offset, size: size, encoding: enc})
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
		for range numRows {
			s := cbuf.Uvarint()
			v := string(cbuf.Bytes(int(s)))
			c.Values = append(c.Values, v)
		}
		if cbuf.Err() != nil {
			return nil, cbuf.Err()
		}
		return c, nil
	}

	return nil, fmt.Errorf("unknown type")
}
