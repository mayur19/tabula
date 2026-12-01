// Package conformance runs reference cases against the engine.
//
// A suite is a directory with a model.json and a cases.json. Every expected
// value in the shipped suites was computed by hand from the CSV files next
// to them; tests/conformance/mini/README.md shows the working.
package conformance

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tabula/internal/eval"
	"tabula/internal/load"
	"tabula/internal/model"
	"tabula/internal/notimpl"
	"tabula/internal/value"
)

// Suite is a parsed cases.json.
type Suite struct {
	Name      string  `json:"suite"`
	ModelFile string  `json:"model"`
	Tolerance float64 `json:"tolerance"`
	Cases     []Case  `json:"cases"`
	dir       string
}

// Case is one reference query.
type Case struct {
	ID       string   `json:"id"`
	Area     string   `json:"area"`
	Title    string   `json:"title"`
	Tasks    []string `json:"tasks,omitempty"`
	Define   *Define  `json:"define,omitempty"`
	Evaluate string   `json:"evaluate"`
	GroupBy  []string `json:"groupBy,omitempty"`
	Filters  []Filter `json:"filters,omitempty"`
	Expect   Expect   `json:"expect"`
}

// Define holds query-scoped definitions.
type Define struct {
	Measures []load.DefinitionFile `json:"measures,omitempty"`
	Columns  []load.DefinitionFile `json:"columns,omitempty"`
}

// Filter is a column filter with JSON values.
type Filter struct {
	Column string `json:"column"`
	Values []any  `json:"values"`
}

// Expect is either a list of rows or an error code.
type Expect struct {
	Rows  []ExpectRow `json:"rows,omitempty"`
	Error string      `json:"error,omitempty"`
}

// ExpectRow is one expected result row. null means blank.
type ExpectRow struct {
	Keys  []any `json:"keys"`
	Value any   `json:"value"`
}

// Load reads dir/cases.json.
func Load(dir string) (*Suite, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	if err != nil {
		return nil, err
	}
	var s Suite
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "cases.json"), err)
	}
	if s.ModelFile == "" {
		s.ModelFile = "model.json"
	}
	if s.Tolerance == 0 {
		s.Tolerance = 1e-9
	}
	s.dir = dir
	seen := map[string]bool{}
	for _, c := range s.Cases {
		if seen[c.ID] {
			return nil, fmt.Errorf("duplicate case id %s", c.ID)
		}
		seen[c.ID] = true
	}
	return &s, nil
}

// LoadModel loads the suite's model.
func (s *Suite) LoadModel() (*model.Model, error) {
	return load.LoadModel(filepath.Join(s.dir, s.ModelFile))
}

// Status is the outcome of one case.
type Status string

const (
	Pass           Status = "pass"
	Fail           Status = "fail"
	NotImplemented Status = "not-implemented"
	Error          Status = "error"
)

// Result is the outcome of one case.
type Result struct {
	ID       string        `json:"id"`
	Area     string        `json:"area"`
	Title    string        `json:"title"`
	Status   Status        `json:"status"`
	Detail   string        `json:"detail,omitempty"`
	Task     string        `json:"task,omitempty"`
	Duration time.Duration `json:"durationNs"`
}

// Report summarises a run.
type Report struct {
	Suite   string            `json:"suite"`
	Total   int               `json:"total"`
	Counts  map[Status]int    `json:"counts"`
	ByArea  map[string][2]int `json:"byArea"` // area -> {passed, total}
	Results []Result          `json:"results"`
}

// Run evaluates every case whose ID or area matches filter ("" means all).
func Run(s *Suite, e *eval.Engine, filter string) *Report {
	rep := &Report{Suite: s.Name, Counts: map[Status]int{}, ByArea: map[string][2]int{}}
	for _, c := range s.Cases {
		if filter != "" && !matches(c, filter) {
			continue
		}
		start := time.Now()
		r := runCase(s, e, c)
		r.Duration = time.Since(start)
		rep.Results = append(rep.Results, r)
		rep.Total++
		rep.Counts[r.Status]++
		a := rep.ByArea[c.Area]
		a[1]++
		if r.Status == Pass {
			a[0]++
		}
		rep.ByArea[c.Area] = a
	}
	return rep
}

func matches(c Case, filter string) bool {
	for _, f := range strings.Split(filter, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if strings.EqualFold(c.Area, f) || strings.HasPrefix(c.ID, f) {
			return true
		}
	}
	return false
}

func runCase(s *Suite, e *eval.Engine, c Case) Result {
	res := Result{ID: c.ID, Area: c.Area, Title: c.Title}
	q, err := buildQuery(e.Model(), c)
	if err != nil {
		res.Status, res.Detail = Error, "bad case: "+err.Error()
		return res
	}
	out, err := e.Run(q)
	if err != nil {
		if notimpl.Is(err) {
			res.Status, res.Detail, res.Task = NotImplemented, err.Error(), notimpl.TaskOf(err)
			return res
		}
		if ee, ok := err.(*eval.Error); ok && c.Expect.Error != "" {
			if ee.Code == c.Expect.Error {
				res.Status = Pass
			} else {
				res.Status, res.Detail = Fail, fmt.Sprintf("expected error %s, got %s", c.Expect.Error, ee)
			}
			return res
		}
		res.Status, res.Detail = Fail, "unexpected error: "+err.Error()
		return res
	}
	if c.Expect.Error != "" {
		res.Status, res.Detail = Fail, fmt.Sprintf("expected error %s, got %d row(s)", c.Expect.Error, len(out.Rows))
		return res
	}
	if diff := compare(c.Expect.Rows, out.Rows, s.Tolerance); diff != "" {
		res.Status, res.Detail = Fail, diff
		return res
	}
	res.Status = Pass
	return res
}

func buildQuery(m *model.Model, c Case) (eval.Query, error) {
	q := eval.Query{Evaluate: c.Evaluate}
	for _, g := range c.GroupBy {
		ref, err := model.ParseColumnRef(g)
		if err != nil {
			return q, err
		}
		q.GroupBy = append(q.GroupBy, ref)
	}
	for _, f := range c.Filters {
		ref, err := model.ParseColumnRef(f.Column)
		if err != nil {
			return q, err
		}
		flt := eval.Filter{Column: ref}
		for _, v := range f.Values {
			cv, err := FromJSON(v)
			if err != nil {
				return q, err
			}
			flt.Values = append(flt.Values, cv)
		}
		q.Filters = append(q.Filters, flt)
	}
	if c.Define != nil {
		for _, d := range c.Define.Measures {
			q.Measures = append(q.Measures, model.Measure{Table: d.Table, Name: d.Name, Expression: d.Expression})
		}
		for _, d := range c.Define.Columns {
			q.Columns = append(q.Columns, model.CalcColumn{Table: d.Table, Name: d.Name, Expression: d.Expression})
		}
	}
	return q, nil
}

// FromJSON converts a decoded JSON scalar into a value. Whole numbers
// become Int, other numbers Float, null becomes blank.
func FromJSON(v any) (value.Value, error) {
	switch x := v.(type) {
	case nil:
		return value.BlankValue, nil
	case bool:
		return value.NewBool(x), nil
	case string:
		return value.NewString(x), nil
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			return value.NewInt(int64(x)), nil
		}
		return value.NewFloat(x), nil
	}
	return value.BlankValue, fmt.Errorf("unsupported JSON value %v (%T)", v, v)
}

// ToJSON converts a value to its JSON form: numbers, strings, booleans,
// dates as "YYYY-MM-DD", and blank as null.
func ToJSON(v value.Value) any {
	switch v.K {
	case value.Blank:
		return nil
	case value.Int:
		return v.I
	case value.Float:
		return v.F
	case value.Bool:
		return v.Truth()
	}
	return v.String()
}

func compare(want []ExpectRow, got []eval.Row, tol float64) string {
	if len(want) != len(got) {
		return fmt.Sprintf("expected %d row(s), got %d: %s", len(want), len(got), renderRows(got))
	}
	for i := range want {
		if len(want[i].Keys) != len(got[i].Keys) {
			return fmt.Sprintf("row %d: expected %d key(s), got %d", i, len(want[i].Keys), len(got[i].Keys))
		}
		for k := range want[i].Keys {
			if !same(want[i].Keys[k], got[i].Keys[k], tol) {
				return fmt.Sprintf("row %d key %d: expected %v, got %s", i, k, want[i].Keys[k], show(got[i].Keys[k]))
			}
		}
		if !same(want[i].Value, got[i].Value, tol) {
			return fmt.Sprintf("row %d %v: expected %v, got %s", i, want[i].Keys, want[i].Value, show(got[i].Value))
		}
	}
	return ""
}

func same(want any, got value.Value, tol float64) bool {
	switch w := want.(type) {
	case nil:
		return got.IsBlank()
	case bool:
		return got.K == value.Bool && got.Truth() == w
	case string:
		return (got.K == value.String || got.K == value.Date) && got.String() == w
	case float64:
		g, ok := got.Float64()
		if !ok {
			return false
		}
		return math.Abs(g-w) <= tol+1e-12*math.Abs(w)
	}
	return false
}

func show(v value.Value) string {
	if v.IsBlank() {
		return "blank"
	}
	return fmt.Sprintf("%s (%s)", v.String(), v.K)
}

func renderRows(rows []eval.Row) string {
	var parts []string
	for i, r := range rows {
		if i == 5 {
			parts = append(parts, "...")
			break
		}
		ks := make([]string, len(r.Keys))
		for j, k := range r.Keys {
			ks[j] = show(k)
		}
		parts = append(parts, fmt.Sprintf("[%s]=%s", strings.Join(ks, ","), show(r.Value)))
	}
	return strings.Join(parts, " ")
}

// Areas returns the areas of a report in sorted order.
func (r *Report) Areas() []string {
	out := make([]string, 0, len(r.ByArea))
	for a := range r.ByArea {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// PendingTasks counts not-implemented results per task, most frequent first.
func (r *Report) PendingTasks() []TaskCount {
	m := map[string]int{}
	for _, res := range r.Results {
		if res.Status == NotImplemented {
			m[res.Task]++
		}
	}
	out := make([]TaskCount, 0, len(m))
	for t, n := range m {
		out = append(out, TaskCount{Task: t, Cases: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Cases != out[j].Cases {
			return out[i].Cases > out[j].Cases
		}
		return out[i].Task < out[j].Task
	})
	return out
}

// TaskCount pairs a task with the number of cases it blocks.
type TaskCount struct {
	Task  string `json:"task"`
	Cases int    `json:"cases"`
}
