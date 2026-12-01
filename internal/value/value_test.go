package value

import "testing"

func TestDateRoundTrip(t *testing.T) {
	v, err := ParseDate("2024-02-29")
	if err != nil {
		t.Fatal(err)
	}
	if got := v.String(); got != "2024-02-29" {
		t.Fatalf("got %q", got)
	}
	if DateFromYMD(1970, 1, 2).I != 1 {
		t.Fatalf("epoch offset wrong")
	}
	if !Equal(v, DateFromYMD(2024, 2, 29)) {
		t.Fatalf("dates should be equal")
	}
}

func TestEqualNumericAcrossKinds(t *testing.T) {
	if !Equal(NewInt(3), NewFloat(3)) {
		t.Fatal("3 should equal 3.0")
	}
	if Equal(NewInt(3), NewString("3")) {
		t.Fatal("number must not equal string")
	}
	if !Equal(BlankValue, BlankValue) {
		t.Fatal("blank equals blank")
	}
}

func TestCompareOrder(t *testing.T) {
	ordered := []Value{BlankValue, NewInt(-1), NewFloat(2.5), NewInt(3), DateFromYMD(2020, 1, 1), NewString("a"), NewString("b"), NewBool(false), NewBool(true)}
	for i := 0; i+1 < len(ordered); i++ {
		if Compare(ordered[i], ordered[i+1]) != -1 {
			t.Fatalf("expected %v < %v", ordered[i], ordered[i+1])
		}
		if Compare(ordered[i+1], ordered[i]) != 1 {
			t.Fatalf("expected %v > %v", ordered[i+1], ordered[i])
		}
	}
}

func TestStringForms(t *testing.T) {
	cases := map[string]Value{"": BlankValue, "42": NewInt(42), "0.5": NewFloat(0.5), "true": NewBool(true), "x": NewString("x")}
	for want, v := range cases {
		if v.String() != want {
			t.Errorf("String(%v) = %q, want %q", v.K, v.String(), want)
		}
	}
	if NewInt(2).Key() != NewFloat(2).Key() {
		t.Fatal("numeric keys should agree across kinds")
	}
}
