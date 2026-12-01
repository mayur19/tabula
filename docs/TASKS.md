# Tasks

Every piece of remaining work, grouped by area. Sizes are relative: S (small), M (medium), L (large), XL (very large). Each task lists what it depends on, what it covers, how we decide it is done, and the test that proves it. Stubs in the code name these IDs, and the conformance runner and benchmark harness report which tasks block which cases.

Total: 128 tasks. Done: T-401, T-801. Partly done: T-402.

## Storage and encodings

### T-101 Column segments

- **Size:** L
- **Depends on:** -
- **Scope:** Split every column into fixed-size segments (default 1,048,576 rows) so encodings, statistics and scans work per segment.
- **Done when:** Tables of any length are stored as segments; Column.Value works across segment boundaries.
- **Proved by:** internal/column: segment boundary tests at sizes 0, 1, N-1, N, N+1.

### T-102 Value encoding for integers

- **Size:** M
- **Depends on:** T-101
- **Scope:** Store integers as (value - base) / scale with the narrowest width that fits.
- **Done when:** SaleID and key columns use at most 2 bytes per row on the generated model.
- **Proved by:** column tests for negative ranges, gcd scaling, overflow fallback.

### T-103 Bit-packing of codes

- **Size:** M
- **Depends on:** T-101
- **Scope:** Pack dictionary codes and value-encoded integers at the minimum bit width.
- **Done when:** Random access stays O(1); 1..32 bit widths round-trip.
- **Proved by:** Exhaustive round-trip test per width; fuzz test.

### T-104 Run-length encoding

- **Size:** M
- **Depends on:** T-101
- **Scope:** RLE for columns whose sorted segments contain long runs.
- **Done when:** RLE chosen automatically when it is smaller; scans iterate runs without expanding.
- **Proved by:** Round-trip and scan-over-runs tests.

### T-105 Sorted dictionaries and merge

- **Size:** M
- **Depends on:** T-101
- **Scope:** Sort dictionaries per column; merge across segments; codes order-preserving.
- **Done when:** Range predicates on strings can be evaluated on codes.
- **Proved by:** Dictionary merge tests; ordering property test.

### T-106 Encoding selector

- **Size:** M
- **Depends on:** T-102,T-103,T-104
- **Scope:** Pick the smallest encoding per segment using statistics.
- **Done when:** Selector decisions are deterministic and logged by `tabula info`.
- **Proved by:** Golden test of choices on the generated model.

### T-107 Float encoding

- **Size:** M
- **Depends on:** T-102
- **Scope:** Detect fixed-decimal floats (prices) and store as scaled integers; fall back to raw.
- **Done when:** Amount and Cost columns use under 4 bytes per row without changing any value.
- **Proved by:** Round-trip test on 1M generated prices, bit-exact.

### T-108 Date encoding

- **Size:** S
- **Depends on:** T-102
- **Scope:** Encode dates as offsets from the segment minimum.
- **Done when:** Date columns use at most 2 bytes per row on the generated model.
- **Proved by:** column tests.

### T-109 Boolean columns

- **Size:** S
- **Depends on:** T-101
- **Scope:** Add bool columns stored as bitmaps; loader support for true/false.
- **Done when:** NewBuilder(TypeBool) works; CSV loader accepts true/false/1/0.
- **Proved by:** column and load tests.

### T-110 Compact blank markers

- **Size:** S
- **Depends on:** T-101
- **Scope:** Store blank markers per segment, omitted when a segment has none.
- **Done when:** Blank bitmap memory is zero for columns without blanks.
- **Proved by:** Memory accounting test.

### T-111 Segment statistics

- **Size:** M
- **Depends on:** T-101
- **Scope:** Min, max, distinct estimate and blank count per segment.
- **Done when:** Statistics are exact for min/max/blank count.
- **Proved by:** Statistics tests on generated data.

### T-112 Native table writer

- **Size:** L
- **Depends on:** T-106
- **Scope:** Binary format with header, segment directory, encodings and checksums (SPEC 3.7).
- **Done when:** Writes a 10M-row table in under 5 s.
- **Proved by:** Golden header bytes test; checksum test.

### T-113 Native table reader

- **Size:** L
- **Depends on:** T-112
- **Scope:** Read the native format without re-encoding.
- **Done when:** Read(Write(t)) is value-identical to t; corrupt files fail with a clear error.
- **Proved by:** Round-trip and corruption tests.

### T-114 Model snapshots

- **Size:** M
- **Depends on:** T-113
- **Scope:** Save and reopen a whole model, including definitions.
- **Done when:** SaveSnapshot/LoadSnapshot round-trip on the mini and generated models.
- **Proved by:** load tests; benchmark L01.

### T-115 Row order optimisation

- **Size:** L
- **Depends on:** T-104
- **Scope:** Choose a sort order for each table that maximises RLE gains.
- **Done when:** Compression ratio improves by at least 20% over insertion order on the generated model.
- **Proved by:** Benchmark M02 before/after.

### T-116 Per-column memory report

- **Size:** S
- **Depends on:** T-106
- **Scope:** `tabula info` prints encoding, bytes and bytes/row per column.
- **Done when:** Numbers add up to Model.MemBytes.
- **Proved by:** CLI golden test.

### T-117 Memory budget met

- **Size:** XL
- **Depends on:** T-102,T-103,T-104,T-107,T-108,T-115
- **Scope:** Meet M01 (<=16 B per fact row) and M02 (>=4.5x) at 10M rows.
- **Done when:** `make bench` reports PASS for M01 and M02.
- **Proved by:** Benchmarks M01, M02.

### T-118 Decimal type

- **Size:** M
- **Depends on:** T-102
- **Scope:** Fixed-point decimal with 4 fractional digits for exact money arithmetic.
- **Done when:** SUM over decimals is exact; mixing with float follows SPEC 6.5.
- **Proved by:** value and eval tests.

## Query engine

### T-201 Vectorized scan

- **Size:** L
- **Depends on:** T-101
- **Scope:** Scan segments in batches of 4,096 values with typed kernels.
- **Done when:** No per-row interface calls in hot paths.
- **Proved by:** Benchmark B01; kernel unit tests.

### T-202 Bitmap filters

- **Size:** M
- **Depends on:** T-201
- **Scope:** Represent row sets as compressed bitmaps instead of []int.
- **Done when:** Filters on 10M rows allocate under 2 MB.
- **Proved by:** Bitmap ops tests; B02.

### T-203 Predicates on encoded data

- **Size:** L
- **Depends on:** T-105,T-202
- **Scope:** Evaluate equality, IN and range predicates on codes.
- **Done when:** No value decoding for dictionary predicates.
- **Proved by:** Predicate tests; B02, B03.

### T-204 Segment elimination

- **Size:** M
- **Depends on:** T-111,T-203
- **Scope:** Skip segments whose statistics rule out a predicate.
- **Done when:** Selective filters touch only matching segments.
- **Proved by:** Counter-based test.

### T-205 Hash group-by on codes

- **Size:** L
- **Depends on:** T-201
- **Scope:** Group by dictionary codes with dense arrays when cardinality allows.
- **Done when:** B03 within budget.
- **Proved by:** Group-by correctness tests vs naive implementation.

### T-206 Multi-column group-by

- **Size:** M
- **Depends on:** T-205
- **Scope:** Group by several columns including across tables (after propagation).
- **Done when:** REL-011 passes.
- **Proved by:** Conformance REL-011.

### T-207 Aggregation kernels

- **Size:** L
- **Depends on:** T-201
- **Scope:** SUM/COUNT/MIN/MAX/DISTINCTCOUNT kernels on encoded data.
- **Done when:** Kernels match naive results on random data.
- **Proved by:** Property tests.

### T-208 Logical plan

- **Size:** L
- **Depends on:** T-501
- **Scope:** Translate formulas into a plan of storage requests and formula steps.
- **Done when:** `tabula query -explain` prints the plan.
- **Proved by:** Golden plans (T-910).

### T-209 Storage requests

- **Size:** L
- **Depends on:** T-208
- **Scope:** Push aggregation and filters into storage requests answered by scans.
- **Done when:** Formula evaluation never iterates fact rows directly.
- **Proved by:** Instrumented test counting fact-row visits.

### T-210 Storage request cache

- **Size:** M
- **Depends on:** T-209
- **Scope:** Cache storage request results per query.
- **Done when:** Repeated subexpressions in a query hit the cache.
- **Proved by:** Cache hit counter test.

### T-211 Relationship join index

- **Size:** M
- **Depends on:** T-302
- **Scope:** Map fact key codes to dimension rows.
- **Done when:** Join index build for 10M rows under 300 ms.
- **Proved by:** Join index tests.

### T-212 Semi-join propagation

- **Size:** L
- **Depends on:** T-211,T-202
- **Scope:** Turn dimension filters into fact bitmaps via the join index.
- **Done when:** B04 and B05 within budget.
- **Proved by:** Benchmarks B04, B05.

### T-213 Ordering and top-N of results

- **Size:** S
- **Depends on:** -
- **Scope:** Optional order-by and limit on query results.
- **Done when:** API accepts orderBy and limit.
- **Proved by:** api tests.

### T-214 Multiple measures per query

- **Size:** M
- **Depends on:** -
- **Scope:** Evaluate several expressions for the same group-by in one query.
- **Done when:** Results have one value column per expression.
- **Proved by:** eval and api tests.

### T-215 Cancellation and timeouts

- **Size:** M
- **Depends on:** T-201
- **Scope:** Context-based cancellation checked between batches.
- **Done when:** Queries stop within 50 ms of cancellation.
- **Proved by:** Cancellation test.

### T-216 Query profile

- **Size:** M
- **Depends on:** T-208
- **Scope:** Timing and row counts per plan step.
- **Done when:** API returns a profile when asked.
- **Proved by:** api test.

## Model and relationships

### T-301 Model validation

- **Size:** M
- **Depends on:** -
- **Scope:** Validate types, duplicate names and relationship columns on load.
- **Done when:** Invalid models fail with errors that name the file and field.
- **Proved by:** load tests.

### T-302 Cardinality detection

- **Size:** M
- **Depends on:** T-301
- **Scope:** Detect one-to-many vs one-to-one; reject many-to-many without a bridge.
- **Done when:** Relationship whose one side has duplicates is rejected.
- **Proved by:** model tests.

### T-303 Blank member for orphans

- **Size:** M
- **Depends on:** T-302
- **Scope:** Track orphan keys; expose the blank member per SPEC 4.4.
- **Done when:** REL-001, REL-006, REL-012, TBL-003, TBL-004 pass.
- **Proved by:** Conformance cases listed.

### T-304 Filter propagation one to many

- **Size:** XL
- **Depends on:** T-302
- **Scope:** Propagate filter context along active relationships from the one side to the many side, through chains.
- **Done when:** All REL-* cases pass except those needing other tasks.
- **Proved by:** Conformance area relationships.

### T-305 Bidirectional propagation

- **Size:** L
- **Depends on:** T-304
- **Scope:** Propagate many-to-one when a relationship (or CROSSFILTER) says BOTH.
- **Done when:** BID-001, BID-002, BID-004 pass.
- **Proved by:** Conformance area bidirectional.

### T-306 Inactive relationships

- **Size:** M
- **Depends on:** T-304
- **Scope:** Inactive relationships carry no filters unless activated.
- **Done when:** INA-* pass with T-515.
- **Proved by:** Conformance area inactive.

### T-307 Ambiguity detection

- **Size:** L
- **Depends on:** T-304,T-305
- **Scope:** Reject models or evaluations with more than one active path between two tables.
- **Done when:** AMBIGUOUS_PATH error names both paths.
- **Proved by:** New model fixture with a diamond.

### T-308 Path resolution

- **Size:** M
- **Depends on:** T-304
- **Scope:** Resolve the relationship chain between any two tables.
- **Done when:** Model.Path implemented.
- **Proved by:** model tests.

### T-309 Bridge tables

- **Size:** L
- **Depends on:** T-305
- **Scope:** Many-to-many through a bridge table with bidirectional filtering.
- **Done when:** New conformance suite 'bridge' passes.
- **Proved by:** New fixture with hand-computed results.

### T-310 Date table validation

- **Size:** S
- **Depends on:** -
- **Scope:** The marked date table must have unique, contiguous dates.
- **Done when:** Invalid date tables are rejected at load.
- **Proved by:** load tests.

### T-311 Calculated columns

- **Size:** L
- **Depends on:** T-510
- **Scope:** Evaluate calculated columns in dependency order and store them encoded.
- **Done when:** CTX-007, CTX-008, RLT-005 pass.
- **Proved by:** Conformance cases listed.

### T-312 Calculated tables

- **Size:** M
- **Depends on:** T-311,T-520
- **Scope:** Tables defined by table expressions.
- **Done when:** Calculated tables can be related and queried.
- **Proved by:** eval tests.

### T-313 Model reload

- **Size:** M
- **Depends on:** T-114
- **Scope:** Reload the model on SIGHUP or API call without dropping requests.
- **Done when:** In-flight queries finish on the old model.
- **Proved by:** api test.

### T-314 Hierarchies

- **Size:** S
- **Depends on:** -
- **Scope:** Declare Year > Quarter > Month style hierarchies in model.json.
- **Done when:** Exposed by /api/model.
- **Proved by:** api test.

## Language

### T-401 Lexer

- **Size:** S
- **Depends on:** -
- **Scope:** Complete token set, comments, escapes, positions.
- **Done when:** Done.
- **Proved by:** internal/lang tests.

### T-402 Parser

- **Size:** M
- **Depends on:** T-401
- **Scope:** Full expression grammar of SPEC 5.2.
- **Done when:** Done for expressions; keep in sync with SPEC.
- **Proved by:** internal/lang tests.

### T-403 Definition scripts

- **Size:** S
- **Depends on:** T-402
- **Scope:** MEASURE/COLUMN script files loaded alongside model.json.
- **Done when:** Model files may reference a .tdef script.
- **Proved by:** load tests.

### T-404 Name binding

- **Size:** L
- **Depends on:** T-402
- **Scope:** Resolve tables, columns, measures, variables and keyword arguments before evaluation.
- **Done when:** Binding errors carry positions; evaluation never sees unresolved names.
- **Proved by:** binder tests.

### T-405 Type checking

- **Size:** L
- **Depends on:** T-404
- **Scope:** Infer scalar vs table types and value kinds.
- **Done when:** Type errors detected before evaluation.
- **Proved by:** checker tests.

### T-406 Error positions

- **Size:** S
- **Depends on:** T-404
- **Scope:** Every user-facing error carries line and column.
- **Done when:** API returns position for syntax and binding errors.
- **Proved by:** api tests.

### T-407 Measure dependency graph

- **Size:** M
- **Depends on:** T-404
- **Scope:** Detect cycles between measures and calculated columns at load time.
- **Done when:** CYCLE errors list the cycle.
- **Proved by:** model tests.

### T-408 Formatter

- **Size:** M
- **Depends on:** T-402
- **Scope:** Pretty-print formulas canonically.
- **Done when:** Format(Parse(s)) is stable.
- **Proved by:** Round-trip property test.

### T-409 Function signatures

- **Size:** M
- **Depends on:** T-404
- **Scope:** Arity and argument kinds checked from the catalog.
- **Done when:** ARGS errors quote the signature.
- **Proved by:** eval tests.

### T-410 Comparisons and logic

- **Size:** M
- **Depends on:** T-502
- **Scope:** =, <>, <, <=, >, >=, IN, AND, OR, NOT, MIN/MAX over text.
- **Done when:** BLK-013 passes with T-413.
- **Proved by:** eval tests.

### T-411 Text functions

- **Size:** M
- **Depends on:** -
- **Scope:** &, CONCAT, LEFT, RIGHT, UPPER, LOWER, LEN, FORMAT.
- **Done when:** Functions follow SPEC 7.6.
- **Proved by:** eval tests.

### T-412 Math functions

- **Size:** S
- **Depends on:** -
- **Scope:** ROUND, ABS, POWER, MOD, SQRT.
- **Done when:** Functions follow SPEC 7.6.
- **Proved by:** eval tests.

### T-413 Logic and blank functions

- **Size:** M
- **Depends on:** T-410
- **Scope:** IF, SWITCH, COALESCE, ISBLANK, BLANK.
- **Done when:** BLK-009, BLK-010, BLK-013 pass.
- **Proved by:** Conformance cases listed.

### T-414 Date functions

- **Size:** M
- **Depends on:** -
- **Scope:** DATE, YEAR, MONTH, DAY, EOMONTH, DATEDIFF.
- **Done when:** TIM-014 passes with T-608.
- **Proved by:** eval tests.

## Evaluation semantics

### T-501 Evaluation context

- **Size:** XL
- **Depends on:** T-304
- **Scope:** Replace the single-table context with a full filter context (per-column filters, table filters) and a row-context stack.
- **Done when:** All currently passing cases still pass; contexts are immutable values.
- **Proved by:** eval tests.

### T-502 Blank semantics

- **Size:** M
- **Depends on:** T-501
- **Scope:** Blank in comparisons, logic and conversions (SPEC 6.4).
- **Done when:** BLK-013 passes.
- **Proved by:** eval tests.

### T-503 DIVIDE

- **Size:** S
- **Depends on:** -
- **Scope:** DIVIDE with optional alternate result.
- **Done when:** BLK-006..008 pass.
- **Proved by:** Conformance cases listed.

### T-504 Measure references in row context

- **Size:** M
- **Depends on:** T-509
- **Scope:** A measure reference inside a row context performs context transition.
- **Done when:** CTX-001, CTX-004..006, CTX-009 pass.
- **Proved by:** Conformance area context.

### T-505 CALC

- **Size:** XL
- **Depends on:** T-501
- **Scope:** CALC with boolean and table filter arguments, override semantics.
- **Done when:** FLT-001..004, FLT-006..009 pass.
- **Proved by:** Conformance area filters.

### T-506 KEEPFILTERS

- **Size:** M
- **Depends on:** T-505
- **Scope:** Intersect instead of override.
- **Done when:** FLT-005 passes.
- **Proved by:** Conformance FLT-005.

### T-507 ALL and REMOVEFILTERS

- **Size:** L
- **Depends on:** T-505
- **Scope:** Table and column forms, expanded-table semantics.
- **Done when:** FLT-001, FLT-002, FLT-010, FLT-011, FLT-016, TBL-005 pass.
- **Proved by:** Conformance cases listed.

### T-508 ALLEXCEPT

- **Size:** M
- **Depends on:** T-507
- **Scope:** Remove all filters on a table except listed columns.
- **Done when:** FLT-003 passes.
- **Proved by:** Conformance FLT-003.

### T-509 Context transition

- **Size:** L
- **Depends on:** T-501
- **Scope:** Turn the current row context into filters.
- **Done when:** CTX-003 passes.
- **Proved by:** Conformance CTX-003.

### T-510 Row context for calculated columns

- **Size:** M
- **Depends on:** T-501
- **Scope:** Calculated columns evaluate with one row context per row.
- **Done when:** CTX-008 passes with T-311.
- **Proved by:** Conformance CTX-008.

### T-511 Iterators

- **Size:** L
- **Depends on:** T-501
- **Scope:** SUMX, AVERAGEX, MINX, MAXX, COUNTX.
- **Done when:** ITR-* pass except those needing other tasks.
- **Proved by:** Conformance area iterators.

### T-512 FILTER

- **Size:** M
- **Depends on:** T-511
- **Scope:** Row-by-row table filtering.
- **Done when:** FLT-007, ITR-001, CTX-005 pass.
- **Proved by:** Conformance cases listed.

### T-513 VALUES and DISTINCT

- **Size:** M
- **Depends on:** T-303
- **Scope:** Distinct values under the filter context, with the blank member.
- **Done when:** REL-012, TBL-001, TBL-003, TBL-004 pass.
- **Proved by:** Conformance cases listed.

### T-514 RELATED and RELATEDTABLE

- **Size:** M
- **Depends on:** T-304,T-511
- **Scope:** Follow relationships from a row context.
- **Done when:** RLT-* pass.
- **Proved by:** Conformance area related.

### T-515 USEREL

- **Size:** M
- **Depends on:** T-306
- **Scope:** Activate an inactive relationship for one CALC.
- **Done when:** INA-001, INA-002, TIM-012 pass.
- **Proved by:** Conformance cases listed.

### T-516 CROSSFILTER

- **Size:** M
- **Depends on:** T-305
- **Scope:** Change relationship direction for one CALC.
- **Done when:** BID-001, BID-002, BID-004 pass.
- **Proved by:** Conformance cases listed.

### T-517 LET variables

- **Size:** M
- **Depends on:** T-501
- **Scope:** Variables evaluated once where defined, lexical scope, shadowing.
- **Done when:** VAR-* pass.
- **Proved by:** Conformance area variables.

### T-518 More aggregations

- **Size:** M
- **Depends on:** T-207
- **Scope:** AVERAGE, DISTINCTCOUNT, COUNTBLANK.
- **Done when:** BLK-011, BLK-012, BID-003, TBL-002 pass.
- **Proved by:** Conformance cases listed.

### T-519 Filter inspection

- **Size:** M
- **Depends on:** T-501
- **Scope:** SELECTEDVALUE, HASONEVALUE, ISFILTERED.
- **Done when:** FLT-012..015 pass.
- **Proved by:** Conformance cases listed.

### T-520 Table construction

- **Size:** L
- **Depends on:** T-511
- **Scope:** Table constructors, GROUPBY, ADDCOLUMNS, SELECTCOLUMNS.
- **Done when:** TBL-006 passes.
- **Proved by:** Conformance TBL-006; eval tests.

### T-521 Ranking

- **Size:** M
- **Depends on:** T-520
- **Scope:** TOPN and RANKX with ties.
- **Done when:** Hand-computed ranking suite passes.
- **Proved by:** New conformance cases.

### T-522 Error propagation

- **Size:** S
- **Depends on:** T-511
- **Scope:** Errors inside iterators fail the whole expression.
- **Done when:** ITR-006 passes.
- **Proved by:** Conformance ITR-006.

## Time intelligence

### T-601 Date context inspection

- **Size:** S
- **Depends on:** T-501
- **Scope:** Earliest and latest visible dates of the date table.
- **Done when:** TIM-003 passes with T-602.
- **Proved by:** eval tests.

### T-602 Period-to-date

- **Size:** M
- **Depends on:** T-601
- **Scope:** YEARTODATE, QUARTERTODATE, MONTHTODATE.
- **Done when:** TIM-001..003, TIM-010, TIM-011, TIM-013, TIM-017 pass.
- **Proved by:** Conformance area time.

### T-603 SHIFTDATES

- **Size:** L
- **Depends on:** T-601
- **Scope:** Shift by day/month/quarter/year with whole-month rules (SPEC 8.3).
- **Done when:** TIM-004..006, TIM-009 pass.
- **Proved by:** Conformance cases listed.

### T-604 DATESBACK

- **Size:** M
- **Depends on:** T-601
- **Scope:** Rolling windows of whole periods (SPEC 8.4).
- **Done when:** TIM-007, TIM-008 pass.
- **Proved by:** Conformance cases listed.

### T-605 SAMEPERIODLASTYEAR

- **Size:** S
- **Depends on:** T-603
- **Scope:** Alias for SHIFTDATES(col, -1, YEAR).
- **Done when:** Matches TIM-005 result.
- **Proved by:** eval test.

### T-606 Fiscal years

- **Size:** M
- **Depends on:** T-602
- **Scope:** Configurable year-end month for period functions.
- **Done when:** New fixture with a June year end passes.
- **Proved by:** New conformance cases.

### T-607 Opening and closing balances

- **Size:** M
- **Depends on:** T-602
- **Scope:** Semi-additive balances over a snapshot fact table.
- **Done when:** New inventory fixture passes.
- **Proved by:** New conformance suite.

### T-608 DATESBETWEEN

- **Size:** S
- **Depends on:** T-601,T-414
- **Scope:** Inclusive date ranges.
- **Done when:** TIM-014 passes.
- **Proved by:** Conformance TIM-014.

### T-609 Date table checks

- **Size:** S
- **Depends on:** T-310
- **Scope:** Time intelligence only on the marked date table.
- **Done when:** TIM-016 passes.
- **Proved by:** Conformance TIM-016.

### T-610 ISO week calendars

- **Size:** M
- **Depends on:** T-602
- **Scope:** Week-based period functions.
- **Done when:** New week fixture passes.
- **Proved by:** New conformance cases.

## Performance and concurrency

### T-701 Parallel scans

- **Size:** L
- **Depends on:** T-201
- **Scope:** Scan segments on 4 workers.
- **Done when:** B01 under 10 ms on 4 cores.
- **Proved by:** Benchmark B01; race detector clean.

### T-702 Parallel aggregation merge

- **Size:** M
- **Depends on:** T-701,T-205
- **Scope:** Per-worker partial aggregates merged deterministically.
- **Done when:** Results identical to single-threaded runs.
- **Proved by:** Determinism test.

### T-703 Result cache

- **Size:** M
- **Depends on:** T-209
- **Scope:** Cache final results keyed by normalized query.
- **Done when:** B10 under 5 ms.
- **Proved by:** Benchmark B10.

### T-704 Budgets B01, B02

- **Size:** M
- **Depends on:** T-203,T-701
- **Scope:** Meet the single-table budgets.
- **Done when:** B01 and B02 PASS at 10M rows.
- **Proved by:** make bench.

### T-705 Budgets B03, B07

- **Size:** L
- **Depends on:** T-205,T-518
- **Scope:** Meet grouped and distinct-count budgets.
- **Done when:** B03 and B07 PASS.
- **Proved by:** make bench.

### T-706 Budgets B04 to B06

- **Size:** L
- **Depends on:** T-212,T-505
- **Scope:** Meet relationship-filtered budgets.
- **Done when:** B04, B05, B06 PASS.
- **Proved by:** make bench.

### T-707 Budget B08

- **Size:** L
- **Depends on:** T-602
- **Scope:** Time intelligence over 10M rows.
- **Done when:** B08 PASS.
- **Proved by:** make bench.

### T-708 Budget B09

- **Size:** L
- **Depends on:** T-504,T-209
- **Scope:** Iterator with context transition pushed into one storage request.
- **Done when:** B09 PASS.
- **Proved by:** make bench.

### T-709 Load budget

- **Size:** M
- **Depends on:** T-114
- **Scope:** Reopen a 10M-row snapshot quickly.
- **Done when:** L01 PASS.
- **Proved by:** make bench.

### T-710 Memory limits

- **Size:** M
- **Depends on:** T-116
- **Scope:** Configurable memory ceiling; clear error when exceeded.
- **Done when:** Loading past the limit fails cleanly.
- **Proved by:** load test.

## HTTP API and canvas

### T-801 Model endpoint

- **Size:** S
- **Depends on:** -
- **Scope:** GET /api/model.
- **Done when:** Done.
- **Proved by:** api tests.

### T-802 Query endpoint

- **Size:** M
- **Depends on:** T-214
- **Scope:** POST /api/query with multiple measures, order and limit.
- **Done when:** SPEC 10.2 fully implemented.
- **Proved by:** api tests.

### T-803 API errors

- **Size:** S
- **Depends on:** T-406
- **Scope:** Consistent error codes and positions.
- **Done when:** Every error path tested.
- **Proved by:** api tests.

### T-804 Concurrency limits

- **Size:** M
- **Depends on:** T-215
- **Scope:** Limit concurrent queries; per-query timeout.
- **Done when:** Excess requests get 429.
- **Proved by:** api tests.

### T-805 Canvas layout

- **Size:** M
- **Depends on:** -
- **Scope:** Page with a grid of visual containers.
- **Done when:** Visuals can be added, moved and removed.
- **Proved by:** Playwright test (T-813).

### T-806 Table and matrix visual

- **Size:** M
- **Depends on:** T-805
- **Scope:** Matrix with row and column groups and totals.
- **Done when:** Matrix renders REL-011 correctly.
- **Proved by:** Playwright test.

### T-807 Bar chart

- **Size:** M
- **Depends on:** T-805
- **Scope:** SVG bar chart.
- **Done when:** Renders categories and values with axes.
- **Proved by:** Playwright test.

### T-808 Line chart

- **Size:** M
- **Depends on:** T-805
- **Scope:** SVG line chart over dates.
- **Done when:** Renders month series.
- **Proved by:** Playwright test.

### T-809 Slicer

- **Size:** M
- **Depends on:** T-805
- **Scope:** List slicer that sets filters.
- **Done when:** Selecting a value filters other visuals.
- **Proved by:** Playwright test.

### T-810 Cross-filtering

- **Size:** L
- **Depends on:** T-807,T-809
- **Scope:** Clicking a data point filters other visuals.
- **Done when:** Bar click updates table visual.
- **Proved by:** Playwright test.

### T-811 Measure editor

- **Size:** M
- **Depends on:** T-406
- **Scope:** Editor with error highlighting from the API.
- **Done when:** Syntax errors underline the right position.
- **Proved by:** Playwright test.

### T-812 Saved reports

- **Size:** M
- **Depends on:** T-805
- **Scope:** Save and load report definitions as JSON.
- **Done when:** /api/reports implemented.
- **Proved by:** api and Playwright tests.

### T-813 Canvas end-to-end tests

- **Size:** M
- **Depends on:** T-805
- **Scope:** Playwright suite run headless in Chrome.
- **Done when:** `make e2e` runs offline.
- **Proved by:** e2e suite.

### T-814 Large result rendering

- **Size:** M
- **Depends on:** T-806
- **Scope:** Virtualised table for 100k rows.
- **Done when:** Scrolling stays under 16 ms per frame.
- **Proved by:** Playwright performance test.

## Tooling and verification

### T-901 Second conformance suite

- **Size:** L
- **Depends on:** -
- **Scope:** A larger hand-verified suite (snowflake, bridge, fiscal calendar).
- **Done when:** 150+ new cases with worked calculations.
- **Proved by:** make conformance.

### T-902 Generator options

- **Size:** S
- **Depends on:** -
- **Scope:** Skew, orphan rate and size flags on tabgen.
- **Done when:** Flags documented and pinned by fingerprints.
- **Proved by:** gen tests.

### T-903 Snapshot fact table

- **Size:** M
- **Depends on:** T-902
- **Scope:** Generate an inventory snapshot table for balances.
- **Done when:** Deterministic fingerprint.
- **Proved by:** gen tests.

### T-904 Benchmark regression gate

- **Size:** S
- **Depends on:** -
- **Scope:** Compare bench JSON against a stored baseline.
- **Done when:** `make bench-compare` flags >10% regressions.
- **Proved by:** bench tests.

### T-905 Parser fuzzing

- **Size:** S
- **Depends on:** T-402
- **Scope:** Go fuzz target for Parse.
- **Done when:** No panics after 10 minutes of fuzzing.
- **Proved by:** Fuzz test.

### T-906 Differential testing

- **Size:** L
- **Depends on:** T-501
- **Scope:** A slow, obviously-correct reference evaluator compared against the engine on random queries.
- **Done when:** Zero mismatches on 10,000 random queries.
- **Proved by:** Differential test.

### T-907 Full check target

- **Size:** S
- **Depends on:** -
- **Scope:** `make check` runs vet, tests, tsc and conformance strict mode for pinned cases.
- **Done when:** Single command for contributors.
- **Proved by:** Makefile.

### T-908 Query REPL

- **Size:** S
- **Depends on:** -
- **Scope:** Interactive `tabula repl`.
- **Done when:** History and multi-line input.
- **Proved by:** Manual + unit tests.

### T-909 Language reference

- **Size:** S
- **Depends on:** T-409
- **Scope:** Generate the function reference from the catalog.
- **Done when:** docs/FUNCTIONS.md is generated and checked in.
- **Proved by:** Generator test.

### T-910 Golden plans

- **Size:** S
- **Depends on:** T-208
- **Scope:** Golden tests for explain output.
- **Done when:** Plans stable across runs.
- **Proved by:** Golden tests.
