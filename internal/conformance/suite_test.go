package conformance

import (
	"path/filepath"
	"testing"

	"tabula/internal/eval"
)

func miniSuite(t *testing.T) (*Suite, *eval.Engine) {
	t.Helper()
	s, err := Load(filepath.Join("..", "..", "tests", "conformance", "mini"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	return s, eval.New(m)
}

// TestMiniSuiteIsWellFormed checks that every case parses into a query and
// that no case reports a harness error. Failing and not-implemented cases
// are expected while the engine is incomplete; run `make conformance` for
// the score.
func TestMiniSuiteIsWellFormed(t *testing.T) {
	s, e := miniSuite(t)
	if len(s.Cases) < 100 {
		t.Fatalf("mini suite should have at least 100 cases, has %d", len(s.Cases))
	}
	rep := Run(s, e, "")
	for _, r := range rep.Results {
		if r.Status == Error {
			t.Errorf("%s: %s", r.ID, r.Detail)
		}
	}
}

// TestImplementedAreasPass pins the cases that the current engine must
// pass, so regressions in the implemented slice are caught by go test.
func TestImplementedAreasPass(t *testing.T) {
	s, e := miniSuite(t)
	rep := Run(s, e, "BAS,BLK-001,BLK-002,BLK-003,BLK-004,BLK-005,TIM-015")
	if rep.Total != 24 {
		t.Fatalf("expected 24 pinned cases, selected %d", rep.Total)
	}
	for _, r := range rep.Results {
		if r.Status != Pass {
			t.Errorf("%s (%s): %s %s", r.ID, r.Title, r.Status, r.Detail)
		}
	}
}

func TestFromJSON(t *testing.T) {
	v, _ := FromJSON(float64(3))
	if v.I != 3 {
		t.Fatal("whole numbers should become ints")
	}
	v, _ = FromJSON(0.5)
	if v.F != 0.5 {
		t.Fatal("fractions should become floats")
	}
	v, _ = FromJSON(nil)
	if !v.IsBlank() {
		t.Fatal("null is blank")
	}
	if ToJSON(v) != nil {
		t.Fatal("blank is null")
	}
}
