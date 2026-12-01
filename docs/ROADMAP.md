# Roadmap

Milestones in the order they should land. Each lists the tasks it needs
and what it unlocks in the conformance suite and the benchmarks.

## M1: Filter context (T-501, T-502, T-304, T-303, T-206)

Replace the single-table context with a real filter context and make
filters flow from dimensions to facts. Unlocks most `relationships`
cases and benchmark B04/B05 (functionally, not yet within budget).

## M2: CALC and the ALL family (T-505 to T-508, T-503, T-413, T-410)

Formulas that change their own filters. Unlocks the `filters` and most
`blank` cases.

## M3: Row context (T-509 to T-514, T-517, T-518, T-519, T-522)

Iterators, context transition, variables, RELATED/RELATEDTABLE, VALUES.
Unlocks `context`, `iterators`, `related`, `variables`, `tables`.

## M4: Relationship options (T-305 to T-309, T-515, T-516)

Bidirectional filtering, inactive relationships, ambiguity checks, bridge
tables. Unlocks `bidirectional` and `inactive`.

## M5: Time intelligence (T-601 to T-610, T-414)

Unlocks `time`. At this point the mini suite should be at 114 / 114.

## M6: Compression (T-101 to T-118)

Segments and encodings. Meets memory budgets M01 and M02.

## M7: Speed (T-201 to T-216, T-701 to T-710)

Vectorised scans on encoded data, storage requests, parallel scans,
caching. Meets the timing budgets.

## M8: Canvas (T-801 to T-814)

Charts, slicers, cross-filtering and saved reports, with Playwright tests.

## Always

Grow the hand-computed suites (T-901) and add differential testing
(T-906) before M7, so speed work can't silently change answers.
