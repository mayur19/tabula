# Tabula

Tabula is an in-memory analytics engine written in Go. You load a few
related tables (say, sales, products, stores and a calendar), define your
business measures once in a small formula language, and ask questions
like "margin by region, year to date, compared with last year". The engine
handles the filtering, the relationships between tables and the date logic
so that every report gets the same numbers.

It's built around three pieces:

- **A compressed column store.** Each column is stored on its own,
  dictionary- and value-encoded, so tens of millions of rows fit
  comfortably in memory and scan fast.
- **A formula language with real filter semantics.** Measures are
  evaluated against a *filter context* (the slicers, group-by rows and
  filters in play). Filters flow along relationships, can be changed inside
  a formula with `CALC`, and turn into row-by-row evaluation with iterators
  like `SUMX`. Time intelligence (`YEARTODATE`, `SHIFTDATES`, `DATESBACK`)
  works off a marked date table.
- **A thin report canvas.** A small web page served by the engine for
  trying formulas and showing results as tables and simple charts.

The engine uses only the Go standard library and works fully offline.

> **Status: early.** The column store, model loading, the formula lexer
> and parser, and single-table aggregation work today. Relationship
> filtering, `CALC`, iterators, variables and time intelligence are
> specified but not built. The engine passes **24 of 114** hand-computed
> reference cases. The remaining work is broken down into
> **128 tasks** in [`docs/TASKS.md`](docs/TASKS.md).

## A taste of the language

```
MEASURE Sales[Total]    := SUM(Sales[Amount])
MEASURE Sales[Margin %] := DIVIDE([Total] - SUM(Sales[Cost]), [Total])

-- share of all stores, whatever filters are active
MEASURE Sales[Store Share] := DIVIDE([Total], CALC([Total], ALL(Store)))

-- running total for the year, and the same period last year
MEASURE Sales[YTD]      := CALC([Total], YEARTODATE(Date[Date]))
MEASURE Sales[YTD LY]   := CALC([YTD], SHIFTDATES(Date[Date], -1, YEAR))

-- variables are evaluated once, where they are defined
MEASURE Sales[Growth]   :=
    LET cur  = [Total],
        prev = CALC([Total], SHIFTDATES(Date[Date], -1, MONTH))
    IN DIVIDE(cur - prev, prev)
```

The full grammar and semantics are in [`docs/SPEC.md`](docs/SPEC.md).

## Building and running

You need Go 1.21 or newer. The canvas also needs Node 22 and npm.

```
make build                     # bin/tabula, bin/tabgen, bin/tabconform, bin/tabbench
make test                      # unit tests

# one-off queries against the small reference model
bin/tabula query -model tests/conformance/mini/model.json \
    -e "SUM(Sales[Amount])" -by "Sales[StoreKey]"

# generate a larger synthetic model and look at it
bin/tabgen -rows 1000000 -out data/retail
bin/tabula info -model data/retail/model.json

# serve the canvas on http://127.0.0.1:8080
make web
bin/tabula serve -model tests/conformance/mini/model.json
```

All data in this repository is synthetic. The generator is deterministic:
the same seed gives the same data on every machine.

## How we know it works

Two tools keep the project honest, and both run offline.

**The conformance suite** (`make conformance`) runs 114 reference queries
against a tiny model in [`tests/conformance/mini`](tests/conformance/mini).
The model is small enough that every expected value was worked out by
hand, and the suite README shows the working. The cases cover filter
context, relationships in both directions, inactive relationships, `ALL`
and friends, context transition, iterators, variables, blanks, division by
zero and time intelligence.

```
suite mini
  basic           18 /  18
  bidirectional    0 /   4
  blank            5 /  13
  context          0 /  10
  filters          0 /  16
  ...
PASS 24 / 114   (fail 0, not implemented 90, error 0)
most blocking tasks: T-505(30) T-511(17) T-304(13) ...
```

**The benchmark harness** (`make bench`) generates a 10-million-row retail
model and checks query times and memory against
[`tests/bench/budgets.json`](tests/bench/budgets.json). For example, a
grand total must take under 10 ms, a group-by through a relationship under
120 ms, and a fact row must use at most 16 bytes once it's encoded (that's
a 4.5x compression ratio). Today the plain storage uses about 72 bytes per
row, so most budgets fail or are pending.

## Project status

| Area | Component | Status |
|------|-----------|--------|
| Storage | Int, float, date and string columns; dictionary encoding for strings | Done |
| | Segments, value encoding, bit-packing, RLE, float/date encodings | Pending (T-101 to T-108) |
| | Native file format, snapshots | Pending (T-112 to T-114) |
| Model | Tables, relationships (declared and validated), marked date table, measures | Done |
| | Cardinality checks, blank member, filter propagation, bidirectional, inactive, ambiguity | Pending (T-302 to T-308) |
| | Calculated columns and tables | Pending (T-311, T-312) |
| Language | Lexer, expression parser, definition scripts parser | Done |
| | Name binding, type checking, function signatures | Pending (T-404 to T-409) |
| Evaluation | SUM, COUNT, COUNTROWS, MIN, MAX; arithmetic with blank rules; top-level measure refs | Done |
| | Single-table filters and group-by | Done |
| | Filter context, CALC, ALL family, iterators, LET, RELATED, VALUES | Pending (T-501 to T-522) |
| | Time intelligence | Pending (T-601 to T-610) |
| Performance | Parallel scans, caching, budgets | Pending (T-701 to T-710) |
| API | `GET /api/model`, `POST /api/query` | Done |
| Canvas | Field list, formula box, table visual | Done |
| | Bar, line, slicer, cross-filtering, saved reports | Pending (T-805 to T-814) |
| Tooling | Data generator, conformance runner, benchmark harness | Done |

## Repository layout

```
cmd/tabula        server and command-line queries
cmd/tabgen        synthetic data generator
cmd/tabconform    conformance runner
cmd/tabbench      benchmark harness
internal/value    scalar values and blank rules
internal/column   column storage and encodings
internal/model    tables, relationships, definitions
internal/load     CSV and model file loading
internal/lang     lexer and parser
internal/eval     evaluator and function catalog
internal/gen      deterministic generator
internal/api      HTTP API
web/              report canvas (TypeScript)
tests/            conformance suites and benchmark budgets
docs/             specification, architecture, roadmap, tasks
```

## Contributing

See [`CONTRIBUTING.md`](CONTRIBUTING.md). Start with
[`docs/ROADMAP.md`](docs/ROADMAP.md) for the order things should land in.

## Licence

MIT. See [`LICENSE`](LICENSE).
