package model

import (
	"testing"

	"tabula/internal/column"
	"tabula/internal/notimpl"
	"tabula/internal/value"
)

func intCol(vals ...int64) column.Column { return column.NewIntColumn(vals, nil) }

func TestParseColumnRef(t *testing.T) {
	cases := map[string]ColumnRef{
		"Sales[Amount]":         {"Sales", "Amount"},
		"'Sales Fact'[Net Amt]": {"Sales Fact", "Net Amt"},
		"T[a]]b]":               {"T", "a]b"},
		"'It''s'[x]":            {"It's", "x"},
	}
	for in, want := range cases {
		got, err := ParseColumnRef(in)
		if err != nil || got != want {
			t.Errorf("ParseColumnRef(%q) = %v, %v; want %v", in, got, err, want)
		}
		if back, _ := ParseColumnRef(got.String()); back != want {
			t.Errorf("round trip of %q failed: %q", in, got.String())
		}
	}
	for _, bad := range []string{"Sales", "[x]", "Sales[]", ""} {
		if _, err := ParseColumnRef(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestTableColumnLengths(t *testing.T) {
	tb := NewTable("T")
	if err := tb.AddColumn("a", intCol(1, 2, 3)); err != nil {
		t.Fatal(err)
	}
	if err := tb.AddColumn("b", intCol(1, 2)); err == nil {
		t.Fatal("expected length mismatch")
	}
	if err := tb.AddColumn("a", intCol(1, 2, 3)); err == nil {
		t.Fatal("expected duplicate error")
	}
	if tb.Rows() != 3 {
		t.Fatalf("rows = %d", tb.Rows())
	}
}

func testModel(t *testing.T) *Model {
	m := New("m")
	sales := NewTable("Sales")
	_ = sales.AddColumn("ProductKey", intCol(1, 1, 2))
	prod := NewTable("Product")
	_ = prod.AddColumn("ProductKey", intCol(1, 2))
	name, _ := column.NewBuilder(column.TypeString)
	_ = name.Append(value.NewString("a"))
	_ = name.Append(value.NewString("b"))
	_ = prod.AddColumn("Name", name.Build())
	for _, tb := range []*Table{sales, prod} {
		if err := m.AddTable(tb); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestRelationshipValidation(t *testing.T) {
	m := testModel(t)
	ok := Relationship{From: ColumnRef{"Sales", "ProductKey"}, To: ColumnRef{"Product", "ProductKey"}, Active: true}
	if err := m.AddRelationship(ok); err != nil {
		t.Fatal(err)
	}
	bad := Relationship{From: ColumnRef{"Sales", "ProductKey"}, To: ColumnRef{"Product", "Name"}, Active: true}
	if err := m.AddRelationship(bad); err == nil {
		t.Fatal("expected type mismatch")
	}
	missing := Relationship{From: ColumnRef{"Sales", "Nope"}, To: ColumnRef{"Product", "ProductKey"}}
	if err := m.AddRelationship(missing); err == nil {
		t.Fatal("expected unknown column")
	}
	if _, err := m.Path("Product", "Sales"); !notimpl.Is(err) {
		t.Fatal("path resolution should be pending")
	}
}

func TestMeasures(t *testing.T) {
	m := testModel(t)
	if err := m.AddMeasure(Measure{Table: "Sales", Name: "Rows", Expression: "COUNTROWS(Sales)"}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddMeasure(Measure{Table: "Sales", Name: "rows", Expression: "1"}); err == nil {
		t.Fatal("measure names are case-insensitive and unique")
	}
	if _, ok := m.Measure("ROWS"); !ok {
		t.Fatal("lookup should ignore case")
	}
}

func TestCrossFilterParse(t *testing.T) {
	if cf, _ := ParseCrossFilter("Both"); cf != Both {
		t.Fatal("expected both")
	}
	if _, err := ParseCrossFilter("sideways"); err == nil {
		t.Fatal("expected error")
	}
}
