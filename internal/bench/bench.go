// Package bench measures query times and memory against the budgets in
// tests/bench/budgets.json (SPEC §12.2).
package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"

	"tabula/internal/conformance"
	"tabula/internal/eval"
	"tabula/internal/gen"
	"tabula/internal/load"
	"tabula/internal/model"
	"tabula/internal/notimpl"
)

// Budgets is the parsed budgets file.
type Budgets struct {
	Rows    int           `json:"rows"`
	Seed    uint64        `json:"seed"`
	Runs    int           `json:"runs"`
	Queries []QueryBudget `json:"queries"`
	Memory  MemoryBudget  `json:"memory"`
	Load    LoadBudget    `json:"load"`
}

// QueryBudget is one timed query.
type QueryBudget struct {
	ID       string               `json:"id"`
	Task     string               `json:"task"`
	Title    string               `json:"title"`
	Evaluate string               `json:"evaluate"`
	GroupBy  []string             `json:"groupBy,omitempty"`
	Filters  []conformance.Filter `json:"filters,omitempty"`
	Cache    bool                 `json:"cache,omitempty"`
	BudgetMs float64              `json:"budgetMs"`
}

// MemoryBudget limits the size of the encoded model.
type MemoryBudget struct {
	Task                string  `json:"task"`
	MaxBytesPerFactRow  float64 `json:"maxBytesPerFactRow"`
	MinCompressionRatio float64 `json:"minCompressionRatio"`
}

// LoadBudget limits how long reopening a saved model may take.
type LoadBudget struct {
	Task  string  `json:"task"`
	MaxMs float64 `json:"maxMs"`
}

// ReadBudgets parses a budgets file.
func ReadBudgets(path string) (*Budgets, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var b Budgets
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if b.Runs <= 0 {
		b.Runs = 5
	}
	return &b, nil
}

// Outcome of one measurement.
type Outcome struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Task     string  `json:"task"`
	Status   string  `json:"status"` // PASS, FAIL, PENDING, ERROR
	Measured float64 `json:"measured"`
	Budget   float64 `json:"budget"`
	Unit     string  `json:"unit"`
	Detail   string  `json:"detail,omitempty"`
}

// Report is the full benchmark result.
type Report struct {
	Rows       int       `json:"rows"`
	GenerateMs float64   `json:"generateMs"`
	Outcomes   []Outcome `json:"outcomes"`
	ScaledDown bool      `json:"scaledDown"`
}

// Passed reports whether every outcome passed.
func (r *Report) Passed() bool {
	for _, o := range r.Outcomes {
		if o.Status != "PASS" {
			return false
		}
	}
	return true
}

// Run generates the model with rows fact rows (0 means the budget's row
// count) and measures every budget.
func Run(b *Budgets, rows int) (*Report, error) {
	if rows <= 0 {
		rows = b.Rows
	}
	cfg := gen.Default(rows)
	if b.Seed != 0 {
		cfg.Seed = b.Seed
	}
	start := time.Now()
	m, err := gen.Generate(cfg)
	if err != nil {
		return nil, err
	}
	rep := &Report{Rows: rows, GenerateMs: ms(time.Since(start)), ScaledDown: rows != b.Rows}
	e := eval.New(m)
	for _, qb := range b.Queries {
		rep.Outcomes = append(rep.Outcomes, timeQuery(e, qb, b.Runs))
	}
	rep.Outcomes = append(rep.Outcomes, memoryOutcomes(m, b.Memory)...)
	rep.Outcomes = append(rep.Outcomes, loadOutcome(m, b.Load))
	return rep, nil
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func timeQuery(e *eval.Engine, qb QueryBudget, runs int) Outcome {
	o := Outcome{ID: qb.ID, Title: qb.Title, Task: qb.Task, Budget: qb.BudgetMs, Unit: "ms"}
	if qb.Cache {
		o.Status, o.Detail = "PENDING", notimpl.New("T-703", "result cache").Error()
		return o
	}
	q, err := toQuery(qb)
	if err != nil {
		o.Status, o.Detail = "ERROR", err.Error()
		return o
	}
	if _, err := e.Run(q); err != nil { // warm-up, also checks support
		if notimpl.Is(err) {
			o.Status, o.Detail = "PENDING", err.Error()
		} else {
			o.Status, o.Detail = "ERROR", err.Error()
		}
		return o
	}
	times := make([]float64, 0, runs)
	for i := 0; i < runs; i++ {
		start := time.Now()
		if _, err := e.Run(q); err != nil {
			o.Status, o.Detail = "ERROR", err.Error()
			return o
		}
		times = append(times, ms(time.Since(start)))
	}
	sort.Float64s(times)
	o.Measured = times[len(times)/2]
	o.Status = verdict(o.Measured <= qb.BudgetMs)
	return o
}

func verdict(ok bool) string {
	if ok {
		return "PASS"
	}
	return "FAIL"
}

func toQuery(qb QueryBudget) (eval.Query, error) {
	q := eval.Query{Evaluate: qb.Evaluate}
	for _, g := range qb.GroupBy {
		ref, err := model.ParseColumnRef(g)
		if err != nil {
			return q, err
		}
		q.GroupBy = append(q.GroupBy, ref)
	}
	for _, f := range qb.Filters {
		ref, err := model.ParseColumnRef(f.Column)
		if err != nil {
			return q, err
		}
		flt := eval.Filter{Column: ref}
		for _, v := range f.Values {
			cv, err := conformance.FromJSON(v)
			if err != nil {
				return q, err
			}
			flt.Values = append(flt.Values, cv)
		}
		q.Filters = append(q.Filters, flt)
	}
	return q, nil
}

func memoryOutcomes(m *model.Model, mb MemoryBudget) []Outcome {
	sales, _ := m.Table("Sales")
	perRow := 0.0
	if sales.Rows() > 0 {
		perRow = float64(sales.MemBytes()) / float64(sales.Rows())
	}
	ratio := float64(m.RawBytes()) / float64(m.MemBytes())
	return []Outcome{
		{ID: "M01", Title: "encoded bytes per fact row", Task: mb.Task, Measured: perRow, Budget: mb.MaxBytesPerFactRow,
			Unit: "B/row", Status: verdict(perRow <= mb.MaxBytesPerFactRow)},
		{ID: "M02", Title: "model compression ratio (higher is better)", Task: mb.Task, Measured: ratio, Budget: mb.MinCompressionRatio,
			Unit: "x", Status: verdict(ratio >= mb.MinCompressionRatio)},
	}
}

func loadOutcome(m *model.Model, lb LoadBudget) Outcome {
	o := Outcome{ID: "L01", Title: "reopen a saved model snapshot", Task: lb.Task, Budget: lb.MaxMs, Unit: "ms"}
	if err := load.SaveSnapshot(nil, m); err != nil {
		o.Status, o.Detail = "PENDING", err.Error()
		return o
	}
	o.Status, o.Detail = "ERROR", "snapshot timing not wired up yet"
	return o
}
