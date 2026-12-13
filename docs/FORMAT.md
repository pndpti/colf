## layout

```
["COLF" magic, 4 bytes][version, 1 byte]
[row group 0: column 0 chunk][column 1 chunk] ...
[row group 1: column 0 chunk][column 1 chunk] ...
...
[footer bytes]
[footer length, uint32 little-endian]
["COLF" magic, 4 bytes]
```

Rows are split into row groups of at most `groupSize` rows (the last group
may be smaller). Each group holds one chunk per column, in schema order.

## column chunk

Each chunk holds only its group's rows.

plain (encoding 0):
- int64: each value as 8 bytes little-endian
- string: each value as uvarint length + bytes

dictionary (encoding 1, strings only):
```
uvarint dictCount
dictCount × (uvarint length + bytes)   distinct values, in first-seen order
numRows × uvarint index                index into the dictionary, per row
```

The writer picks whichever encoding is smaller for each string chunk.

## footer

```
uvarint numCols
per column:
  uvarint nameLen + name bytes
  1 byte type (0 = int64, 1 = string)
uvarint numGroups
per group:
  uvarint numRows
  per column (schema order):
    1 byte encoding (0 = plain, 1 = dictionary)
    uvarint offset   (from start of file)
    uvarint size     (bytes)
```
