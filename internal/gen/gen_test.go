package gen

import (
	"testing"

	"tabula/internal/eval"
)

func small() Config {
	c := Default(20000)
	c.Products, c.Stores, c.Customers, c.Years = 300, 20, 2000, 2
	return c
}

func TestDeterministic(t *testing.T) {
	a, err := Generate(small())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Generate(small())
	if Fingerprint(a) != Fingerprint(b) {
		t.Fatal("same config must give identical data")
	}
	other := small()
	other.Seed++
	c, _ := Generate(other)
	if Fingerprint(a) == Fingerprint(c) {
		t.Fatal("different seeds should give different data")
	}
}

// TestGoldenFingerprint pins the generator output. If you change the
// generator on purpose, update the constant and say so in the commit; the
// benchmark budgets and any stored reference results depend on it.
func TestGoldenFingerprint(t *testing.T) {
	m, err := Generate(small())
	if err != nil {
		t.Fatal(err)
	}
	const want = "7fe136a136e33bf9"
	if got := Fingerprint(m); got != want {
		t.Fatalf("fingerprint = %s, want %s", got, want)
	}
}

func TestShape(t *testing.T) {
	cfg := small()
	m, err := Generate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sales, _ := m.Table("Sales")
	if sales.Rows() != cfg.SalesRows {
		t.Fatalf("sales rows = %d", sales.Rows())
	}
	d, _ := m.Table("Date")
	if d.Rows() != 731 { // 2020 is a leap year
		t.Fatalf("date rows = %d", d.Rows())
	}
	if len(m.Relationships) != 5 || m.DateTable != "Date" {
		t.Fatal("relationships or date table missing")
	}
	e := eval.New(m)
	res, err := e.Run(eval.Query{Evaluate: "COUNTROWS(Sales) - COUNT(Sales[Amount])"})
	if err != nil {
		t.Fatal(err)
	}
	if blanks := res.Rows[0].Value.I; blanks < 1 || blanks > 100 {
		t.Fatalf("expected a handful of blank amounts, got %d", blanks)
	}
	res, err = e.Run(eval.Query{Evaluate: "MAX(Sales[ProductKey])"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rows[0].Value.I <= int64(cfg.Products) {
		t.Fatal("expected at least one orphan product key")
	}
}

func TestRandUniform(t *testing.T) {
	r := NewRand(1)
	var buckets [10]int
	for i := 0; i < 100000; i++ {
		buckets[r.Intn(10)]++
	}
	for i, b := range buckets {
		if b < 9500 || b > 10500 {
			t.Fatalf("bucket %d has %d values", i, b)
		}
	}
}
