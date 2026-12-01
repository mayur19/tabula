package load

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tabula/internal/model"
	"tabula/internal/notimpl"
)

const salesCSV = `Id,Day,Region,Amount,Qty
1,2024-01-02,North,10.5,2
2,2024-01-03,,,3
3,2024-01-03,South,7,
`

var salesSpec = []ColumnSpec{
	{Name: "Region", Type: "string"},
	{Name: "Id", Type: "int"},
	{Name: "Day", Type: "date"},
	{Name: "Amount", Type: "float"},
	{Name: "Qty", Type: "int"},
}

func TestReadCSV(t *testing.T) {
	tb, err := ReadCSV(strings.NewReader(salesCSV), "Sales", salesSpec)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Rows() != 3 {
		t.Fatalf("rows = %d", tb.Rows())
	}
	region, _ := tb.Column("Region")
	if region.Value(0).S != "North" || !region.IsBlank(1) {
		t.Fatal("region wrong")
	}
	amt, _ := tb.Column("Amount")
	if amt.Value(0).F != 10.5 || !amt.IsBlank(1) {
		t.Fatal("amount wrong")
	}
	day, _ := tb.Column("Day")
	if day.Value(2).String() != "2024-01-03" {
		t.Fatal("day wrong")
	}
	if got := tb.ColumnNames()[0]; got != "Region" {
		t.Fatalf("columns should follow the spec order, got %s first", got)
	}
}

func TestReadCSVErrors(t *testing.T) {
	_, err := ReadCSV(strings.NewReader("Id\nx\n"), "T", []ColumnSpec{{Name: "Id", Type: "int"}})
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("expected line number in error, got %v", err)
	}
	_, err = ReadCSV(strings.NewReader("Id\n1\n"), "T", []ColumnSpec{{Name: "Missing", Type: "int"}})
	if err == nil {
		t.Fatal("expected missing column error")
	}
}

func TestSaveAndLoadModel(t *testing.T) {
	tb, err := ReadCSV(strings.NewReader(salesCSV), "Sales", salesSpec)
	if err != nil {
		t.Fatal(err)
	}
	m := model.New("demo")
	_ = m.AddTable(tb)
	_ = m.AddMeasure(model.Measure{Table: "Sales", Name: "Total", Expression: "SUM(Sales[Amount])"})
	dir := t.TempDir()
	if err := SaveModel(m, dir); err != nil {
		t.Fatal(err)
	}
	back, err := LoadModel(filepath.Join(dir, "model.json"))
	if err != nil {
		t.Fatal(err)
	}
	bt, ok := back.Table("Sales")
	if !ok || bt.Rows() != 3 {
		t.Fatal("table lost in round trip")
	}
	var a, b bytes.Buffer
	_ = WriteCSV(&a, tb)
	_ = WriteCSV(&b, bt)
	if a.String() != b.String() {
		t.Fatalf("round trip changed data:\n%s\nvs\n%s", a.String(), b.String())
	}
	if _, ok := back.Measure("Total"); !ok {
		t.Fatal("measure lost")
	}
}

func TestLoadMiniSuiteModel(t *testing.T) {
	path := filepath.Join("..", "..", "tests", "conformance", "mini", "model.json")
	if _, err := os.Stat(path); err != nil {
		t.Skip("mini suite not present")
	}
	m, err := LoadModel(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Relationships) != 4 || m.DateTable != "Date" {
		t.Fatalf("unexpected mini model: %d relationships, date table %q", len(m.Relationships), m.DateTable)
	}
	d, _ := m.Table("Date")
	if d.Rows() != 731 {
		t.Fatalf("date table should cover 2023-2024 (731 days), has %d", d.Rows())
	}
}

func TestNativeFormatPending(t *testing.T) {
	if err := WriteNative(nil, nil); !notimpl.Is(err) {
		t.Fatal("native writer should be pending")
	}
	if _, err := ReadNative(nil); !notimpl.Is(err) {
		t.Fatal("native reader should be pending")
	}
}
