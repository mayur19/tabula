# Contributing to Tabula

Thanks for taking a look. Tabula is early, and most of the work is listed
in [`docs/TASKS.md`](docs/TASKS.md). Pick a task, say so in an issue, and
send a pull request when it's ready.

## Ground rules

- **Standard library only.** The engine must build with `go build` and no
  third-party modules. The canvas uses TypeScript and nothing else.
- **Tests come with the change.** A task is done when its "Proved by" tests
  exist and pass. If a task makes conformance cases pass, add their IDs to
  `TestImplementedAreasPass` in `internal/conformance/suite_test.go` so they
  stay passing.
- **Reference values are hand-computed.** Never paste engine output into
  `cases.json`. Work the answer out from the CSV files and add the working
  to the suite README if it isn't obvious.
- **Budgets don't move to make a change pass.** If a budget looks wrong,
  open an issue with measurements.
- **Stubs name their task.** Use `notimpl.New("T-xxx", "...")` for anything
  you leave unfinished.

## Before you push

```
make check          # gofmt, vet, unit tests
make conformance    # score against the hand-computed suite
make bench-small    # quick benchmark run (budgets apply at 10M rows: make bench)
cd web && npm run build
```

## Commit messages

Conventional style: `feat:`, `fix:`, `perf:`, `test:`, `docs:`, `refactor:`,
`chore:`. Mention the task ID in the body.

## Licence

By contributing you agree that your work is released under the MIT licence.
