# colf

colf is a small columnar file format written in Go. I built it to learn how Parquet works, so it borrows the same basic ideas and leaves out most of the rest.

Values from the same column sit next to each other in the file, so you can read one column without touching the others.

## Features

- Supports `int64` and `string` columns.
- Splits rows into row groups of up to 100,000 rows.
- Dictionary-encodes string columns, but only when that makes them smaller.
- Reads a single column by name. It looks up the column in the footer, then reads just those bytes.

## Usage

Make a test CSV file with 1,000,000 rows:

```bash
go run ./cmd/gen -rows 1000000 -out sales_1m.csv
```

Convert the CSV file to colf:

```bash
go run ./cmd/colf write sales_1m.csv sales.colf
```

Read one column:

```bash
go run ./cmd/colf read sales.colf city
```

The CLI uses a fixed schema: `order_id` and `created_at` (int64), `customer` and `city` (string).

In Go:

```go
err := colf.Write(w, sc, cols)              // cols: *schema.Int64Column or *schema.StringColumn
col, err := colf.ReadColumn("sales.colf", "city")
```

## File format

All integers are uvarint, except where the table gives a different type.

```
"COLF"                      4 bytes, magic
version                     1 byte (1)
row group 0                 one chunk per column, in schema order
row group 1
...
footer
footer length               uint32, little-endian
"COLF"                      4 bytes, magic
```

A reader starts at the end of the file. It reads the last 8 bytes to get the footer length, then it reads the footer.

### Footer

```
numCols
per column:
  nameLen, name bytes
  type                      1 byte: 0 = int64, 1 = string
numGroups
per group:
  numRows
  per column:
    encoding                1 byte: 0 = plain, 1 = dictionary
    offset                  from the start of the file
    size                    in bytes
```

### Column chunk

A chunk holds the values of one column in one row group.

| Type | Encoding | Bytes |
|---|---|---|
| int64 | plain | 8 bytes per value, little-endian |
| string | plain | per value: length, bytes |
| string | dictionary | dictCount, then per distinct value: length, bytes, then per row: index |

### Example

`id = [1, 2]`, `name = ["a", "bb"]`, 1 row per group:

```
43 4F 4C 46 01               "COLF", version 1
01 00 00 00 00 00 00 00      group 0, id: 1
01 61                        group 0, name: "a"
02 00 00 00 00 00 00 00      group 1, id: 2
02 62 62                     group 1, name: "bb"
02                           numCols = 2
02 69 64 00                  "id", int64
04 6E 61 6D 65 01            "name", string
02                           numGroups = 2
01 00 05 08 00 0D 02         group 0: 1 row, id at 5 (8 bytes), name at 13 (2 bytes)
01 00 0F 08 00 17 03         group 1: 1 row, id at 15 (8 bytes), name at 23 (3 bytes)
1A 00 00 00                  footer length = 26
43 4F 4C 46                  "COLF"
```

## Results

I tested colf against a CSV file with 1,000,000 rows of made-up sales data.

| File | Size |
|---|---|
| CSV | 40.7 MB |
| colf, plain only | 38.3 MB |
| colf, with dictionary | 25.9 MB |

Then I timed how long it takes to get the `order_id` column out of each file:

| | CSV | colf |
|---|---|---|
| Time | 76 ms | 3.8 ms |
| Memory allocated | 154 MB | 50 MB |
| Allocations | 2,000,059 | 97 |

colf is about 20x faster here because it skips the other columns. It reads 8 MB, while the CSV reader has to go through the whole file.

To run the benchmarks yourself, make `sales_1m.csv` and `sales.colf` with the commands in [Usage](#usage), then:

```bash
go test -run '^$' -bench . -benchmem .
```

## Tests

```bash
go test ./...
```

See [docs/FORMAT.md](docs/FORMAT.md) for the full specification.
