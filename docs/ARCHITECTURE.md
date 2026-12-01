# Architecture

```
            +-------------+      +-------------+
 CSV / gen ->|   load/gen  |----->|   model     |  tables, relationships,
            +-------------+      +------+------+  measures, date table
                                        |
 formula -> lang (lexer, parser) -> AST |
                                        v
            +--------------------------------------------+
            | eval                                        |
            |  filter context + row contexts (T-501)      |
            |  formula steps  ----> storage requests      |
            |                         (T-208, T-209)       |
            +---------------------------+----------------+
                                        |
                                        v
            +--------------------------------------------+
            | column store: segments, encodings, kernels  |
            +--------------------------------------------+
                                        ^
 api (HTTP) <-> web canvas              | tabconform, tabbench
```

## Layers

- **value**: the tagged scalar used everywhere, including blank. No
  allocations per value.
- **column**: read-only columns built by builders. Today: plain ints and
  floats, 32-bit dates, dictionary strings. Target: segments of about a
  million rows with per-segment encodings and statistics.
- **model**: tables, relationships (many side `From`, one side `To`),
  measures, calculated column definitions, the marked date table.
- **lang**: hand-written lexer and recursive-descent parser producing an
  AST with positions. No evaluation logic lives here.
- **eval**: evaluates an AST in a context. Today the context is "rows of
  one table". The design target splits evaluation into a formula engine
  (contexts, iterators, CALC) and storage requests (filtered scans and
  aggregations pushed down to the column store), with a cache in between.
- **api**: JSON over HTTP; maps evaluation errors to stable codes.
- **web**: TypeScript, no framework, compiled with `tsc`.

## Principles

1. Contexts are immutable values; CALC builds a new one.
2. Formula code never loops over fact rows; it asks the storage layer.
3. Every stub returns `notimpl.Error` with a task ID, so the conformance
   runner and benchmarks can say what blocks what.
4. Generated data is deterministic and pinned by a fingerprint test.
