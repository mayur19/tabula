// Package eval evaluates formulas against a model.
//
// What works today (SPEC §6, "implemented" rows of the README status
// table): queries whose filters, group-by columns and column references
// all live in a single table, using SUM, COUNT, COUNTROWS, MIN and MAX,
// arithmetic with blank rules, and measure references at the top level.
// Everything else returns a not-implemented error that names its task.
package eval

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"tabula/internal/column"
	"tabula/internal/lang"
	"tabula/internal/load"
	"tabula/internal/model"
	"tabula/internal/notimpl"
	"tabula/internal/value"
)

// Filter restricts a column to a set of values (SPEC §9.2).
type Filter struct {
	Column model.ColumnRef
	Values []value.Value
}

// Query is one evaluation request (SPEC §9.1).
type Query struct {
	Evaluate string
	GroupBy  []model.ColumnRef
	Filters  []Filter
	// Measures and Columns are query-scoped definitions. Query measures
	// shadow model measures of the same name.
	Measures []model.Measure
	Columns  []model.CalcColumn
}

// Row is one result row: the group-by keys and the value of the expression.
type Row struct {
	Keys  []value.Value
	Value value.Value
}

// Result is the answer to a Query.
type Result struct {
	KeyColumns []model.ColumnRef
	Rows       []Row
}

// Engine evaluates queries against one model. It is safe for concurrent
// use because it never mutates the model.
type Engine struct {
	m *model.Model
}

// New returns an engine for m.
func New(m *model.Model) *Engine { return &Engine{m: m} }

// Model returns the engine's model.
func (e *Engine) Model() *model.Model { return e.m }

const maxMeasureDepth = 64

// run holds per-query state.
type run struct {
	e        *Engine
	q        *Query
	measures map[string]lang.Node
	depth    int
}

// ctx is the evaluation context. Until filter propagation exists (T-304)
// a context can only constrain a single table: home names that table and
// rows lists its visible rows. An empty home means nothing is filtered.
type ctx struct {
	home string
	rows []int
}

// Run evaluates q.
func (e *Engine) Run(q Query) (*Result, error) {
	expr, err := lang.Parse(q.Evaluate)
	if err != nil {
		return nil, syntaxErr(err)
	}
	r := &run{e: e, q: &q, measures: map[string]lang.Node{}}
	base, err := r.baseContext()
	if err != nil {
		return nil, err
	}
	res := &Result{KeyColumns: q.GroupBy}
	if len(q.GroupBy) == 0 {
		v, err := r.scalar(expr, base)
		if err != nil {
			return nil, err
		}
		res.Rows = []Row{{Value: v}}
		return res, nil
	}
	groups, err := r.groups(base)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		v, err := r.scalar(expr, g.ctx)
		if err != nil {
			return nil, err
		}
		if v.IsBlank() {
			continue
		}
		res.Rows = append(res.Rows, Row{Keys: g.keys, Value: v})
	}
	return res, nil
}

func syntaxErr(err error) error {
	var se *lang.SyntaxError
	if errors.As(err, &se) {
		return &Error{Code: CodeSyntax, Msg: se.Error()}
	}
	return err
}

// baseContext applies the query filters.
func (r *run) baseContext() (ctx, error) {
	home := ""
	for _, f := range r.q.Filters {
		if home == "" {
			home = f.Column.Table
		} else if f.Column.Table != home {
			return ctx{}, notimpl.New("T-304", "filters on more than one table")
		}
	}
	for _, g := range r.q.GroupBy {
		if home == "" {
			home = g.Table
		} else if g.Table != home {
			return ctx{}, notimpl.New("T-304", "group-by and filters on different tables")
		}
	}
	if home == "" {
		return ctx{}, nil
	}
	t, ok := r.e.m.Table(home)
	if !ok {
		return ctx{}, errf(CodeUnknownName, "unknown table %q", home)
	}
	rows := allRows(t.Rows())
	for _, f := range r.q.Filters {
		col, err := r.physical(f.Column)
		if err != nil {
			return ctx{}, err
		}
		want := make([]value.Value, len(f.Values))
		for i, v := range f.Values {
			cv, err := Coerce(col.Type(), v)
			if err != nil {
				return ctx{}, fmt.Errorf("filter on %s: %w", f.Column, err)
			}
			want[i] = cv
		}
		kept := rows[:0:0]
		for _, i := range rows {
			v := col.Value(i)
			for _, w := range want {
				if value.Equal(v, w) {
					kept = append(kept, i)
					break
				}
			}
		}
		rows = kept
	}
	return ctx{home: home, rows: rows}, nil
}

type group struct {
	keys []value.Value
	ctx  ctx
}

// groups splits the base context by the group-by columns. Keys are the
// distinct combinations present in the visible rows, sorted ascending with
// blank first (SPEC §9.3).
func (r *run) groups(base ctx) ([]group, error) {
	cols := make([]column.Column, len(r.q.GroupBy))
	for i, g := range r.q.GroupBy {
		c, err := r.physical(g)
		if err != nil {
			return nil, err
		}
		cols[i] = c
	}
	index := map[string]int{}
	var out []group
	var sb strings.Builder
	for _, row := range base.rows {
		sb.Reset()
		keys := make([]value.Value, len(cols))
		for i, c := range cols {
			keys[i] = c.Value(row)
			sb.WriteString(keys[i].Key())
			sb.WriteByte(0)
		}
		k := sb.String()
		gi, ok := index[k]
		if !ok {
			gi = len(out)
			index[k] = gi
			out = append(out, group{keys: keys, ctx: ctx{home: base.home}})
		}
		out[gi].ctx.rows = append(out[gi].ctx.rows, row)
	}
	sort.SliceStable(out, func(a, b int) bool { return lessKeys(out[a].keys, out[b].keys) })
	return out, nil
}

func lessKeys(a, b []value.Value) bool {
	for i := range a {
		if c := value.Compare(a[i], b[i]); c != 0 {
			return c < 0
		}
	}
	return false
}

func allRows(n int) []int {
	rows := make([]int, n)
	for i := range rows {
		rows[i] = i
	}
	return rows
}

// physical resolves a reference to a stored column.
func (r *run) physical(ref model.ColumnRef) (column.Column, error) {
	t, ok := r.e.m.Table(ref.Table)
	if !ok {
		return nil, errf(CodeUnknownName, "unknown table %q", ref.Table)
	}
	if c, ok := t.Column(ref.Column); ok {
		return c, nil
	}
	if _, ok := r.e.m.CalcColumn(ref); ok {
		return nil, notimpl.New("T-311", "calculated column "+ref.String())
	}
	for _, c := range r.q.Columns {
		if c.Table == ref.Table && c.Name == ref.Column {
			return nil, notimpl.New("T-311", "calculated column "+ref.String())
		}
	}
	return nil, errf(CodeUnknownName, "unknown column %s", ref)
}

// visible returns the rows of table that the context lets through.
func (r *run) visible(table string, c ctx) ([]int, *model.Table, error) {
	t, ok := r.e.m.Table(table)
	if !ok {
		return nil, nil, errf(CodeUnknownName, "unknown table %q", table)
	}
	switch c.home {
	case "":
		return nil, t, nil // nil means every row
	case table:
		return c.rows, t, nil
	}
	return nil, nil, notimpl.New("T-304", fmt.Sprintf("filter propagation from %s to %s", c.home, table))
}

// measure returns the parsed expression of a measure.
func (r *run) measure(name string) (lang.Node, error) {
	key := strings.ToLower(name)
	if n, ok := r.measures[key]; ok {
		return n, nil
	}
	src := ""
	found := false
	for _, m := range r.q.Measures {
		if strings.EqualFold(m.Name, name) {
			src, found = m.Expression, true
			break
		}
	}
	if !found {
		m, ok := r.e.m.Measure(name)
		if !ok {
			return nil, errf(CodeUnknownName, "unknown measure [%s]", name)
		}
		src = m.Expression
	}
	n, err := lang.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("measure [%s]: %w", name, syntaxErr(err))
	}
	r.measures[key] = n
	return n, nil
}

// Coerce converts a filter value to the type of the column it filters, so
// that a JSON string "2024-03-01" can filter a date column.
func Coerce(t column.Type, v value.Value) (value.Value, error) {
	if v.IsBlank() {
		return v, nil
	}
	switch t {
	case column.TypeDate:
		if v.K == value.String {
			return value.ParseDate(v.S)
		}
	case column.TypeInt:
		if v.K == value.Float && v.F == float64(int64(v.F)) {
			return value.NewInt(int64(v.F)), nil
		}
	case column.TypeString:
		if v.K != value.String {
			return value.BlankValue, errf(CodeType, "cannot compare %s value with a string column", v.K)
		}
	}
	return v, nil
}

// ParseFilterValue converts filter text to a value for the given column
// type, using the same rules as CSV cells.
func ParseFilterValue(t column.Type, s string) (value.Value, error) {
	return load.ParseCell(t, s)
}
