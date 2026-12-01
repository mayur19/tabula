# Tabula Specification

This document is normative. "Must" means the conformance suite or a unit
test checks it. Section numbers are referenced from code comments.

## 1. Scope

Tabula loads a model of related tables into memory, evaluates formulas
over it under a filter context, and answers grouped queries over HTTP.

## 2. Data model

### 2.1 Types
`int` (64-bit), `float` (IEEE double), `string`, `date` (calendar day, no
time), `bool` (T-109), `decimal` (T-118).

### 2.2 Blank
Every column may hold blank. An empty CSV cell is blank. An empty string
stored in a string column is blank.

### 2.3 Tables and columns
Tables have unique names; column names are unique within a table. All
columns of a table have the same number of rows.

### 2.4 Relationships
A relationship links a many-side column `From` to a one-side key `To` of
the same type. It is active or inactive and has a cross-filter direction
`single` (one side filters many side) or `both`.

### 2.5 Date table
At most one table is marked as the date table; its key column must be a
date column with unique, contiguous days (T-310).

### 2.6 Model file
`model.json` holds `name`, `tables` (name, CSV file relative to the model
file, typed columns), `relationships` (`from`, `to`, `active` default
true, `crossFilter` default single), `dateTable` (`table`, `column`),
`measures` and `calculatedColumns` (`table`, `name`, `expression`).

## 3. Storage

3.1 Columns are split into segments of 1,048,576 rows (T-101).
3.2 Integer-like data is value encoded (base + scale) and bit-packed
(T-102, T-103). 3.3 Strings use sorted dictionaries; code 0 is blank
(T-105). 3.4 Segments with long runs use RLE (T-104). 3.5 Each segment
keeps min, max, blank count and a distinct estimate (T-111).

3.6 **Compression ratio** is `RawBytes / MemBytes` where raw size counts 8
bytes per int or float, 4 per date and string bytes plus 4 per row.

3.7 The native table format is a header, a segment directory and
checksummed segment payloads (T-112, T-113). 3.8 A snapshot stores a whole
model including definitions (T-114).

## 4. Relationships and filter propagation

4.1 A filter on the one side of an active relationship restricts the many
side to rows whose key matches a visible one-side row (T-304). Filters
travel along chains of relationships.

4.2 With direction `both` (in the model or via `CROSSFILTER`), a filter
on the many side also restricts the one side to keys present in the
visible many-side rows (T-305).

4.3 Inactive relationships carry no filters unless activated with
`USEREL` inside `CALC` (T-306). If two active paths connect the same pair
of tables the model is ambiguous and evaluation fails with
`AMBIGUOUS_PATH` (T-307).

4.4 **Blank member.** When many-side rows reference keys that do not exist
on the one side, the one-side table gains a virtual blank member. It is
never counted by `COUNTROWS(table)`, but it appears in `VALUES(column)` and
as a group-by key. It is excluded by any filter on a column of that table
that does not select blank. Orphan rows are attributed to it.

## 5. Language

### 5.1 Lexical structure
Identifiers start with a letter or `_` and may contain letters, digits,
`_` and `.`. Table names with other characters are written in single
quotes (`'Sales Fact'`); a doubled quote escapes a quote. Column and
measure names are written in brackets (`[Net Amount]`); `]]` escapes `]`.
Strings use double quotes with `""` as escape. Numbers are decimal with
optional fraction and exponent. Comments: `--` or `//` to end of line,
`/* ... */` blocks. Keywords (case-insensitive): `LET IN AND OR NOT TRUE
FALSE`.

### 5.2 Grammar

```
expr     = let | or
let      = "LET" binding { "," binding } "IN" expr
binding  = IDENT "=" expr
or       = and { "OR" and }
and      = not { "AND" not }
not      = "NOT" not | cmp
cmp      = concat [ ("=" | "<>" | "<" | "<=" | ">" | ">=") concat
                  | "IN" "{" [ expr { "," expr } ] "}" ]
concat   = add { "&" add }
add      = mul { ("+" | "-") mul }
mul      = unary { ("*" | "/") unary }
unary    = ("-" | "+") unary | primary
primary  = NUMBER | STRING | "TRUE" | "FALSE" | "(" expr ")"
         | "{" [ expr { "," expr } ] "}"          -- table constructor
         | IDENT "(" [ expr { "," expr } ] ")"    -- function call
         | table "[" name "]"                     -- column reference
         | "[" name "]"                           -- measure reference
         | IDENT | QUOTED                         -- table, variable or keyword
```

5.2.1 Comparison operators do not chain. 5.2.2 A bracket on its own is
always a measure; columns must be table-qualified. 5.2.3 Inside a LET
binding, outside any brackets, a bare `IN` ends the binding; wrap a
membership test in parentheses there.

### 5.3 Names
Measure names are unique across the model, compared case-insensitively.
Variables shadow tables and outer variables.

### 5.6 Definition scripts
`MEASURE Table[Name] := expr` and `COLUMN Table[Name] := expr`
statements, one after another.

## 6. Semantics

6.1 **Filter context**: the set of filters active for an evaluation: query
filters, the current group-by row, and filters added by `CALC`.

6.2 **Row context**: the current row of an iterator or calculated
column. Column references are only valid inside a row context or as
aggregation arguments; otherwise evaluation fails with `CONTEXT`.

6.3 **Context transition**: a measure reference, or `CALC`, evaluated in
a row context first turns the row into filters on every column of that row's
table (T-509). A plain aggregation inside an iterator does not.

6.4 **Blank rules.** `+`/`-`: blank if both operands are blank, else blank
counts as 0. `*`: blank if either operand is blank. `/`: error `DIV0` if
the divisor is blank or zero, else blank if the dividend is blank.
Comparisons treat blank as 0, "" or FALSE according to the other operand,
so `BLANK() = 0` is TRUE. Aggregations skip blanks and return blank when
nothing remains (COUNT and COUNTROWS included).

6.5 Int op Int stays Int except `/`, which yields Float. Mixing with float
yields float.

6.6 `CALC(expr, f1, ...)`: each boolean filter `T[c] op value` replaces
filters on `T[c]`; table filters replace filters on the columns they
contain; `KEEPFILTERS` intersects instead. `ALL(T)` removes filters on `T`
and on every table reachable from `T` towards the one side; `ALL(T[c])`
removes filters on that column only.

6.7 `LET` bindings are evaluated once, in the context where they are
defined, in order.

6.8 Iterators skip blank results; an error in any row fails the whole
expression.

6.9 **Error codes**: `DIV0`, `TYPE`, `UNKNOWN_NAME`, `UNKNOWN_FUNCTION`,
`ARGS`, `CONTEXT`, `CYCLE`, `SYNTAX`, `NOT_DATE_TABLE`, `AMBIGUOUS_PATH`.

## 7. Functions

The authoritative list is `internal/eval/catalog.go`. 7.1 aggregations,
7.2 iterators, 7.3 filter functions, 7.4 table functions, 7.5 logic and
blanks, 7.6 text and math, 7.7 dates. `DIVIDE(n, d, alt)` returns `alt`
(default blank) when `d` is zero or blank. `SELECTEDVALUE(c, alt)` returns
the single visible value of `c`, else `alt`.

## 8. Time intelligence

8.1 Time functions take the key column of the marked date table, else
`NOT_DATE_TABLE`. 8.2 The reference date is the latest visible date;
without date filters it is the last date of the date table.
`YEARTODATE`, `QUARTERTODATE`, `MONTHTODATE` return the dates from the
period start through the reference date.

8.3 `SHIFTDATES(col, n, unit)` shifts every visible date by `n` units,
clamping to month ends. When the visible dates form whole calendar
months, the result is the corresponding whole months. Shifted dates
outside the date table are dropped.

8.4 `DATESBACK(col, n, MONTH)` returns dates from the first day of the
month `n-1` months before the reference month through the reference
date. Likewise for DAY, QUARTER and YEAR.

## 9. Queries

9.1 A query has an expression, optional group-by columns and optional
filters. 9.2 A filter restricts one column to a list of values; values are
coerced to the column type (strings to dates). 9.3 Without group-by the
result is one row, possibly blank. With group-by, rows are the distinct
key combinations visible under the filters, rows whose value is blank are
omitted, and rows are sorted by keys ascending (blank first, then numbers,
dates, strings, booleans).

## 10. HTTP API

10.1 `GET /api/model` returns tables, columns, relationships and measures.
10.2 `POST /api/query` takes `{"evaluate", "groupBy", "filters"}` and
returns `{"columns", "rows", "elapsedMs"}`. Errors return
`{"error": {"code", "message"}}`: 400 for bad requests, 422 for evaluation
errors, 501 for unimplemented features.

## 11. Canvas

A single page served from `web/`: field list, formula box, visuals
(table today; matrix, bar, line, slicer and cross-filtering per T-805 to
T-814).

## 12. Verification

12.1 Conformance suites live under `tests/conformance`. Expected values
are hand-computed; numbers compare within the suite tolerance.

12.2 Budgets in `tests/bench/budgets.json` apply to the generated model at
10,000,000 fact rows on a 4-core, 16 GB machine: the median of the timed
runs after one warm-up, result cache disabled unless the query says
otherwise.
