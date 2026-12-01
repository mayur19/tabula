// Package model holds tables, relationships and definitions.
//
// Relationships are declared and validated here, but nothing follows them
// yet: filter propagation (T-304), bidirectional filtering (T-305),
// inactive relationships (T-306) and ambiguity detection (T-307) are all
// pending.
package model

import (
	"fmt"
	"strings"

	"tabula/internal/column"
	"tabula/internal/notimpl"
)

// ColumnRef names a column as Table[Column].
type ColumnRef struct {
	Table  string
	Column string
}

func (r ColumnRef) String() string {
	t := r.Table
	if strings.ContainsAny(t, " []'") {
		t = "'" + strings.ReplaceAll(t, "'", "''") + "'"
	}
	return t + "[" + strings.ReplaceAll(r.Column, "]", "]]") + "]"
}

// ParseColumnRef parses "Table[Column]" or "'Table Name'[Column]".
func ParseColumnRef(s string) (ColumnRef, error) {
	s = strings.TrimSpace(s)
	open := strings.LastIndex(s, "[")
	if open <= 0 || !strings.HasSuffix(s, "]") {
		return ColumnRef{}, fmt.Errorf("invalid column reference %q", s)
	}
	t := strings.TrimSpace(s[:open])
	if strings.HasPrefix(t, "'") && strings.HasSuffix(t, "'") && len(t) >= 2 {
		t = strings.ReplaceAll(t[1:len(t)-1], "''", "'")
	}
	c := strings.ReplaceAll(s[open+1:len(s)-1], "]]", "]")
	if t == "" || c == "" {
		return ColumnRef{}, fmt.Errorf("invalid column reference %q", s)
	}
	return ColumnRef{Table: t, Column: c}, nil
}

// Table is a named set of equal-length columns.
type Table struct {
	Name  string
	names []string
	cols  []column.Column
	index map[string]int
	rows  int
}

// NewTable returns an empty table.
func NewTable(name string) *Table {
	return &Table{Name: name, index: map[string]int{}, rows: -1}
}

// AddColumn appends a column. All columns must have the same length.
func (t *Table) AddColumn(name string, c column.Column) error {
	if _, dup := t.index[name]; dup {
		return fmt.Errorf("table %s: duplicate column %q", t.Name, name)
	}
	if t.rows >= 0 && c.Len() != t.rows {
		return fmt.Errorf("table %s: column %q has %d rows, table has %d", t.Name, name, c.Len(), t.rows)
	}
	t.rows = c.Len()
	t.index[name] = len(t.cols)
	t.names = append(t.names, name)
	t.cols = append(t.cols, c)
	return nil
}

// Column returns the named column.
func (t *Table) Column(name string) (column.Column, bool) {
	i, ok := t.index[name]
	if !ok {
		return nil, false
	}
	return t.cols[i], true
}

// ColumnNames returns column names in definition order.
func (t *Table) ColumnNames() []string { return append([]string(nil), t.names...) }

// Rows returns the number of rows.
func (t *Table) Rows() int {
	if t.rows < 0 {
		return 0
	}
	return t.rows
}

// MemBytes sums the memory of all columns.
func (t *Table) MemBytes() int {
	n := 0
	for _, c := range t.cols {
		n += c.MemBytes()
	}
	return n
}

// RawBytes sums the naive size of all columns.
func (t *Table) RawBytes() int {
	n := 0
	for _, c := range t.cols {
		n += c.RawBytes()
	}
	return n
}

// CrossFilter is the filter direction of a relationship.
type CrossFilter uint8

const (
	// Single propagates filters from the one side to the many side only.
	Single CrossFilter = iota
	// Both also propagates filters from the many side to the one side.
	Both
)

func (c CrossFilter) String() string {
	if c == Both {
		return "both"
	}
	return "single"
}

// ParseCrossFilter parses "single" or "both".
func ParseCrossFilter(s string) (CrossFilter, error) {
	switch strings.ToLower(s) {
	case "", "single":
		return Single, nil
	case "both":
		return Both, nil
	}
	return Single, fmt.Errorf("unknown cross-filter direction %q", s)
}

// Relationship links a many-side column (From) to a one-side key (To).
type Relationship struct {
	From        ColumnRef
	To          ColumnRef
	Active      bool
	CrossFilter CrossFilter
}

func (r Relationship) String() string {
	state := "active"
	if !r.Active {
		state = "inactive"
	}
	return fmt.Sprintf("%s -> %s (%s, %s)", r.From, r.To, state, r.CrossFilter)
}

// Measure is a named, model-level formula.
type Measure struct {
	Table      string
	Name       string
	Expression string
}

// CalcColumn is a column defined by a formula evaluated per row.
type CalcColumn struct {
	Table      string
	Name       string
	Expression string
}

// Model is a set of tables, relationships and definitions.
type Model struct {
	Name          string
	tables        map[string]*Table
	order         []string
	Relationships []Relationship
	Measures      []Measure
	CalcColumns   []CalcColumn
	DateTable     string // table marked as the date table, "" if none
	DateColumn    string // key column of the date table
}

// New returns an empty model.
func New(name string) *Model {
	return &Model{Name: name, tables: map[string]*Table{}}
}

// AddTable registers a table.
func (m *Model) AddTable(t *Table) error {
	if _, dup := m.tables[t.Name]; dup {
		return fmt.Errorf("duplicate table %q", t.Name)
	}
	m.tables[t.Name] = t
	m.order = append(m.order, t.Name)
	return nil
}

// Table returns the named table.
func (m *Model) Table(name string) (*Table, bool) {
	t, ok := m.tables[name]
	return t, ok
}

// Tables returns tables in registration order.
func (m *Model) Tables() []*Table {
	out := make([]*Table, 0, len(m.order))
	for _, n := range m.order {
		out = append(out, m.tables[n])
	}
	return out
}

// Column resolves a column reference.
func (m *Model) Column(ref ColumnRef) (column.Column, error) {
	t, ok := m.tables[ref.Table]
	if !ok {
		return nil, fmt.Errorf("unknown table %q", ref.Table)
	}
	c, ok := t.Column(ref.Column)
	if !ok {
		return nil, fmt.Errorf("unknown column %s", ref)
	}
	return c, nil
}

// AddRelationship validates and records a relationship. It checks that
// both columns exist and share a type. Cardinality detection and
// referential-integrity checks are T-302 and T-303.
func (m *Model) AddRelationship(r Relationship) error {
	from, err := m.Column(r.From)
	if err != nil {
		return fmt.Errorf("relationship %s: %w", r, err)
	}
	to, err := m.Column(r.To)
	if err != nil {
		return fmt.Errorf("relationship %s: %w", r, err)
	}
	if from.Type() != to.Type() {
		return fmt.Errorf("relationship %s: type mismatch %s vs %s", r, from.Type(), to.Type())
	}
	if r.From.Table == r.To.Table {
		return fmt.Errorf("relationship %s: self relationships are not supported", r)
	}
	m.Relationships = append(m.Relationships, r)
	return nil
}

// MarkDateTable marks table[col] as the model's date table. Validation of
// contiguity and uniqueness is T-310.
func (m *Model) MarkDateTable(table, col string) error {
	c, err := m.Column(ColumnRef{Table: table, Column: col})
	if err != nil {
		return err
	}
	if c.Type() != column.TypeDate {
		return fmt.Errorf("date table key %s[%s] must be a date column", table, col)
	}
	m.DateTable, m.DateColumn = table, col
	return nil
}

// Measure looks up a measure by name. Measure names are unique across the
// model (SPEC §5.3).
func (m *Model) Measure(name string) (Measure, bool) {
	for _, ms := range m.Measures {
		if strings.EqualFold(ms.Name, name) {
			return ms, true
		}
	}
	return Measure{}, false
}

// AddMeasure registers a measure, rejecting duplicate names.
func (m *Model) AddMeasure(ms Measure) error {
	if _, dup := m.Measure(ms.Name); dup {
		return fmt.Errorf("duplicate measure %q", ms.Name)
	}
	if _, ok := m.tables[ms.Table]; !ok {
		return fmt.Errorf("measure %q: unknown home table %q", ms.Name, ms.Table)
	}
	m.Measures = append(m.Measures, ms)
	return nil
}

// CalcColumn looks up a calculated column definition.
func (m *Model) CalcColumn(ref ColumnRef) (CalcColumn, bool) {
	for _, c := range m.CalcColumns {
		if c.Table == ref.Table && c.Name == ref.Column {
			return c, true
		}
	}
	return CalcColumn{}, false
}

// Path returns the chain of relationships that a filter on table from
// follows to reach table to.
func (m *Model) Path(from, to string) ([]Relationship, error) {
	return nil, notimpl.New("T-308", "relationship path resolution")
}

// MemBytes sums memory across all tables.
func (m *Model) MemBytes() int {
	n := 0
	for _, t := range m.tables {
		n += t.MemBytes()
	}
	return n
}

// RawBytes sums naive size across all tables.
func (m *Model) RawBytes() int {
	n := 0
	for _, t := range m.tables {
		n += t.RawBytes()
	}
	return n
}
