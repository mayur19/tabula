package column

import (
	"testing"

	"tabula/internal/notimpl"
	"tabula/internal/value"
)

func build(t *testing.T, typ Type, vals ...value.Value) Column {
	t.Helper()
	b, err := NewBuilder(typ)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vals {
		if err := b.Append(v); err != nil {
			t.Fatal(err)
		}
	}
	return b.Build()
}

func TestIntColumnBlanks(t *testing.T) {
	c := build(t, TypeInt, value.NewInt(5), value.BlankValue, value.NewInt(-2))
	if c.Len() != 3 || c.Type() != TypeInt {
		t.Fatalf("bad column shape")
	}
	if !c.IsBlank(1) || c.IsBlank(0) {
		t.Fatalf("blank tracking wrong")
	}
	if c.Value(2).I != -2 || !c.Value(1).IsBlank() {
		t.Fatalf("values wrong")
	}
}

func TestStringDictionary(t *testing.T) {
	c := build(t, TypeString,
		value.NewString("north"), value.NewString("south"), value.NewString("north"),
		value.BlankValue, value.NewString(""))
	sc := c.(*StringColumn)
	if sc.Cardinality() != 2 {
		t.Fatalf("cardinality = %d, want 2", sc.Cardinality())
	}
	if sc.Codes()[0] != sc.Codes()[2] {
		t.Fatalf("equal strings must share a code")
	}
	if !c.IsBlank(3) || !c.IsBlank(4) {
		t.Fatalf("blank and empty string must both be blank")
	}
	if code, ok := sc.Dict().Code("south"); !ok || sc.Dict().Value(code) != "south" {
		t.Fatalf("dictionary lookup failed")
	}
	if c.RawBytes() != 4*5+5+5+5 {
		t.Fatalf("raw bytes = %d", c.RawBytes())
	}
}

func TestFloatAcceptsInts(t *testing.T) {
	c := build(t, TypeFloat, value.NewInt(2), value.NewFloat(0.5))
	if c.Value(0).F != 2 || c.Value(1).F != 0.5 {
		t.Fatal("float values wrong")
	}
}

func TestDateColumn(t *testing.T) {
	d := value.DateFromYMD(2024, 3, 1)
	c := build(t, TypeDate, d, value.BlankValue)
	if !value.Equal(c.Value(0), d) || !c.IsBlank(1) {
		t.Fatal("date column wrong")
	}
	if c.MemBytes() >= 2*8+8 {
		t.Fatalf("dates should use 4 bytes per row, got %d bytes", c.MemBytes())
	}
}

func TestTypeMismatch(t *testing.T) {
	b, _ := NewBuilder(TypeInt)
	if err := b.Append(value.NewString("x")); err == nil {
		t.Fatal("expected mismatch error")
	}
}

func TestBoolNotImplemented(t *testing.T) {
	if _, err := NewBuilder(TypeBool); !notimpl.Is(err) {
		t.Fatalf("expected not-implemented error, got %v", err)
	}
}

func TestBitmap(t *testing.T) {
	b := NewBitmap(130)
	b.Set(0)
	b.Set(64)
	b.Set(129)
	if b.Count() != 3 || !b.Get(129) || b.Get(128) {
		t.Fatal("bitmap wrong")
	}
}

func TestParseType(t *testing.T) {
	for _, s := range []string{"int", "float", "string", "date", "bool"} {
		ty, err := ParseType(s)
		if err != nil || ty.String() != s {
			t.Fatalf("ParseType(%q) = %v, %v", s, ty, err)
		}
	}
	if _, err := ParseType("decimal"); err == nil {
		t.Fatal("decimal is not a type yet")
	}
}
