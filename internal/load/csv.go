// Package load reads tables and model definitions from disk.
package load

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"tabula/internal/column"
	"tabula/internal/model"
	"tabula/internal/value"
)

// ColumnSpec declares one column of a CSV file.
type ColumnSpec struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ParseCell converts CSV text to a value of the given type. An empty cell
// is blank for every type.
func ParseCell(t column.Type, s string) (value.Value, error) {
	if s == "" {
		return value.BlankValue, nil
	}
	switch t {
	case column.TypeInt:
		i, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return value.BlankValue, fmt.Errorf("invalid int %q", s)
		}
		return value.NewInt(i), nil
	case column.TypeFloat:
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return value.BlankValue, fmt.Errorf("invalid float %q", s)
		}
		return value.NewFloat(f), nil
	case column.TypeDate:
		v, err := value.ParseDate(s)
		if err != nil {
			return value.BlankValue, fmt.Errorf("invalid date %q (want YYYY-MM-DD)", s)
		}
		return v, nil
	case column.TypeString:
		return value.NewString(s), nil
	}
	return value.BlankValue, fmt.Errorf("unsupported column type %v", t)
}

// ReadCSV loads a table from CSV. The first record is a header; every
// declared column must appear in it (order does not matter, extra columns
// are ignored).
func ReadCSV(r io.Reader, name string, specs []ColumnSpec) (*model.Table, error) {
	cr := csv.NewReader(r)
	cr.ReuseRecord = true
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("table %s: reading header: %w", name, err)
	}
	pos := map[string]int{}
	for i, h := range header {
		pos[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	type slot struct {
		idx int
		typ column.Type
		b   column.Builder
	}
	slots := make([]slot, len(specs))
	for i, sp := range specs {
		typ, err := column.ParseType(sp.Type)
		if err != nil {
			return nil, fmt.Errorf("table %s column %s: %w", name, sp.Name, err)
		}
		idx, ok := pos[sp.Name]
		if !ok {
			return nil, fmt.Errorf("table %s: column %q missing from CSV header", name, sp.Name)
		}
		b, err := column.NewBuilder(typ)
		if err != nil {
			return nil, fmt.Errorf("table %s column %s: %w", name, sp.Name, err)
		}
		slots[i] = slot{idx: idx, typ: typ, b: b}
	}
	line := 1
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			return nil, fmt.Errorf("table %s line %d: %w", name, line, err)
		}
		for i := range slots {
			s := &slots[i]
			v, err := ParseCell(s.typ, rec[s.idx])
			if err != nil {
				return nil, fmt.Errorf("table %s line %d column %s: %w", name, line, specs[i].Name, err)
			}
			if err := s.b.Append(v); err != nil {
				return nil, fmt.Errorf("table %s line %d column %s: %w", name, line, specs[i].Name, err)
			}
		}
	}
	t := model.NewTable(name)
	for i, s := range slots {
		if err := t.AddColumn(specs[i].Name, s.b.Build()); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// WriteCSV writes a table as CSV with a header row.
func WriteCSV(w io.Writer, t *model.Table) error {
	cw := csv.NewWriter(w)
	names := t.ColumnNames()
	if err := cw.Write(names); err != nil {
		return err
	}
	cols := make([]column.Column, len(names))
	for i, n := range names {
		cols[i], _ = t.Column(n)
	}
	rec := make([]string, len(names))
	for r := 0; r < t.Rows(); r++ {
		for i, c := range cols {
			rec[i] = c.Value(r).String()
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
