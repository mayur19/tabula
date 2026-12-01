package eval

import (
	"testing"

	"tabula/internal/column"
	"tabula/internal/model"
	"tabula/internal/notimpl"
	"tabula/internal/value"
)

// tiny builds a two-table model in memory:
//
//	Sales(Store int, Amount float, Qty int)  rows: (1,10,1) (1,blank,2) (2,5,3)
//	Store(Store int, Region string)          rows: (1,"N") (2,"S")
func tiny(t *testing.T) *Engine {
	t.Helper()
	m := model.New("tiny")
	sales := model.NewTable("Sales")
	blank := column.NewBitmap(3)
	blank.Set(1)
	must(t, sales.AddColumn("Store", column.NewIntColumn([]int64{1, 1, 2}, nil)))
	must(t, sales.AddColumn("Amount", column.NewFloatColumn([]float64{10, 0, 5}, blank)))
	must(t, sales.AddColumn("Qty", column.NewIntColumn([]int64{1, 2, 3}, nil)))
	store := model.NewTable("Store")
	must(t, store.AddColumn("Store", column.NewIntColumn([]int64{1, 2}, nil)))
	rb, _ := column.NewBuilder(column.TypeString)
	_ = rb.Append(value.NewString("N"))
	_ = rb.Append(value.NewString("S"))
	must(t, store.AddColumn("Region", rb.Build()))
	must(t, m.AddTable(sales))
	must(t, m.AddTable(store))
	must(t, m.AddRelationship(model.Relationship{From: model.ColumnRef{Table: "Sales", Column: "Store"}, To: model.ColumnRef{Table: "Store", Column: "Store"}, Active: true}))
	must(t, m.AddMeasure(model.Measure{Table: "Sales", Name: "Total", Expression: "SUM(Sales[Amount])"}))
	must(t, m.AddMeasure(model.Measure{Table: "Sales", Name: "Loop", Expression: "[Loop] + 1"}))
	return New(m)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func scalar(t *testing.T, e *Engine, q Query) value.Value {
	t.Helper()
	res, err := e.Run(q)
	if err != nil {
		t.Fatalf("%s: %v", q.Evaluate, err)
	}
	if len(res.Rows) != 1 {
		t.Fatalf("%s: expected one row, got %d", q.Evaluate, len(res.Rows))
	}
	return res.Rows[0].Value
}

func TestAggregates(t *testing.T) {
	e := tiny(t)
	cases := map[string]string{
		"SUM(Sales[Amount])":   "15",
		"SUM(Sales[Qty])":      "6",
		"COUNT(Sales[Amount])": "2",
		"COUNTROWS(Sales)":     "3",
		"MIN(Sales[Amount])":   "5",
		"MAX(Sales[Qty])":      "3",
		"[Total] * 2":          "30",
		"-[Total]":             "-15",
		"SUM(Sales[Qty]) / 4":  "1.5",
		"7 - 2 * 3":            "1",
		"1.5 + 1":              "2.5",
	}
	for expr, want := range cases {
		if got := scalar(t, e, Query{Evaluate: expr}).String(); got != want {
			t.Errorf("%s = %s, want %s", expr, got, want)
		}
	}
}

func TestFiltersAndGroups(t *testing.T) {
	e := tiny(t)
	f := []Filter{{Column: model.ColumnRef{Table: "Sales", Column: "Store"}, Values: []value.Value{value.NewInt(1)}}}
	if v := scalar(t, e, Query{Evaluate: "SUM(Sales[Amount])", Filters: f}); v.F != 10 {
		t.Fatalf("filtered sum = %v", v)
	}
	res, err := e.Run(Query{Evaluate: "SUM(Sales[Qty])", GroupBy: []model.ColumnRef{{Table: "Sales", Column: "Store"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || res.Rows[0].Value.I != 3 || res.Rows[1].Value.I != 3 {
		t.Fatalf("groups = %+v", res.Rows)
	}
	// Groups whose value is blank are dropped.
	res, _ = e.Run(Query{Evaluate: "SUM(Sales[Amount])", GroupBy: []model.ColumnRef{{Table: "Sales", Column: "Qty"}}})
	if len(res.Rows) != 2 {
		t.Fatalf("blank group should be omitted: %+v", res.Rows)
	}
}

func TestErrors(t *testing.T) {
	e := tiny(t)
	code := func(expr string) string {
		_, err := e.Run(Query{Evaluate: expr})
		if ee, ok := err.(*Error); ok {
			return ee.Code
		}
		if notimpl.Is(err) {
			return "PENDING"
		}
		return "?"
	}
	cases := map[string]string{
		"SUM(Sales[Amount]) / 0":              CodeDivZero,
		"SUM(":                                CodeSyntax,
		"NOPE(1)":                             CodeUnknownFunction,
		"SUM(Sales[Missing])":                 CodeUnknownName,
		"[Missing]":                           CodeUnknownName,
		"Sales[Amount]":                       CodeContext,
		"Sales":                               CodeType,
		"SUM(1)":                              CodeArgs,
		"SUM(Sales[Qty], 1)":                  CodeArgs,
		"[Loop]":                              CodeCycle,
		"CALC([Total])":                       "PENDING",
		"SUM(Store[Store]) + SUM(Sales[Qty])": "?",
	}
	delete(cases, "SUM(Store[Store]) + SUM(Sales[Qty])") // allowed: no filters, each table unfiltered
	for expr, want := range cases {
		if got := code(expr); got != want {
			t.Errorf("%s: got %s, want %s", expr, got, want)
		}
	}
	f := []Filter{{Column: model.ColumnRef{Table: "Store", Column: "Region"}, Values: []value.Value{value.NewString("N")}}}
	_, err := e.Run(Query{Evaluate: "SUM(Sales[Amount])", Filters: f})
	if notimpl.TaskOf(err) != "T-304" {
		t.Fatalf("cross-table filter should point at T-304, got %v", err)
	}
}

func TestArithBlankRules(t *testing.T) {
	b := value.BlankValue
	one := value.NewInt(1)
	check := func(op string, x, y value.Value, want string) {
		t.Helper()
		v, err := Arith(op, x, y)
		if err != nil {
			t.Fatalf("%v %s %v: %v", x, op, y, err)
		}
		if got := v.String(); got != want {
			t.Errorf("%v %s %v = %q, want %q", x, op, y, got, want)
		}
	}
	check("+", b, one, "1")
	check("-", one, b, "1")
	check("+", b, b, "")
	check("*", b, one, "")
	check("/", b, one, "")
	if _, err := Arith("/", one, b); err == nil {
		t.Fatal("division by blank must be DIV0")
	}
	if _, err := Arith("+", one, value.NewString("x")); err == nil {
		t.Fatal("text in arithmetic must be a type error")
	}
}

func TestCatalogConsistency(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range Catalog {
		if seen[f.Name] {
			t.Errorf("duplicate catalog entry %s", f.Name)
		}
		seen[f.Name] = true
		if !f.Implemented && f.Task == "" {
			t.Errorf("%s: pending functions must name a task", f.Name)
		}
	}
}

func TestCoerce(t *testing.T) {
	v, err := Coerce(column.TypeDate, value.NewString("2024-03-16"))
	if err != nil || v.K != value.Date {
		t.Fatalf("date coercion failed: %v %v", v, err)
	}
	if _, err := Coerce(column.TypeString, value.NewInt(1)); err == nil {
		t.Fatal("number against string column should fail")
	}
}
