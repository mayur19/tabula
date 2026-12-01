package bench

import (
	"path/filepath"
	"testing"
)

func TestBudgetsFileParses(t *testing.T) {
	b, err := ReadBudgets(filepath.Join("..", "..", "tests", "bench", "budgets.json"))
	if err != nil {
		t.Fatal(err)
	}
	if b.Rows < 10_000_000 {
		t.Fatalf("budgets must be defined at 10M+ rows, got %d", b.Rows)
	}
	if len(b.Queries) < 10 {
		t.Fatalf("expected at least 10 timed queries, got %d", len(b.Queries))
	}
	for _, q := range b.Queries {
		if q.BudgetMs <= 0 || q.Task == "" {
			t.Errorf("%s: budget and task are required", q.ID)
		}
		if _, err := toQuery(q); err != nil {
			t.Errorf("%s: %v", q.ID, err)
		}
	}
}

// TestHarnessSmallScale runs the harness end to end on a tiny model. Only
// the mechanics are checked here; the budgets apply at full scale.
func TestHarnessSmallScale(t *testing.T) {
	b, err := ReadBudgets(filepath.Join("..", "..", "tests", "bench", "budgets.json"))
	if err != nil {
		t.Fatal(err)
	}
	b.Runs = 1
	rep, err := Run(b, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.ScaledDown {
		t.Fatal("a 5000-row run must be flagged as scaled down")
	}
	seen := map[string]string{}
	for _, o := range rep.Outcomes {
		seen[o.ID] = o.Status
		if o.Status == "ERROR" {
			t.Errorf("%s: %s", o.ID, o.Detail)
		}
	}
	if seen["B01"] == "PENDING" || seen["B01"] == "" {
		t.Fatal("B01 uses only implemented features and must be measured")
	}
}
