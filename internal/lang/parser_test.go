package lang

import (
	"strings"
	"testing"
)

func TestLexTokens(t *testing.T) {
	toks, err := Lex(`'Sales Fact'[Net Amt] <= 3.5e2 & "a""b" -- comment
	/* block */ [Total] <> x := {1}`)
	if err != nil {
		t.Fatal(err)
	}
	want := []Kind{QuotedIdent, Bracket, LtEq, Number, Amp, String, Bracket, NotEq, Ident, Define, LBrace, Number, RBrace, EOF}
	if len(toks) != len(want) {
		t.Fatalf("got %d tokens, want %d: %v", len(toks), len(want), toks)
	}
	for i, k := range want {
		if toks[i].Kind != k {
			t.Errorf("token %d: got %v, want %v", i, toks[i].Kind, k)
		}
	}
	if toks[0].Text != "Sales Fact" || toks[5].Text != `a"b` {
		t.Fatalf("decoded text wrong: %q %q", toks[0].Text, toks[5].Text)
	}
	if toks[6].Pos.Line != 2 {
		t.Fatalf("line tracking wrong: %v", toks[6].Pos)
	}
}

func TestLexErrors(t *testing.T) {
	for _, src := range []string{`"open`, `[open`, `'open`, `/* open`, `1e`, `12abc`, `#`, `[]`} {
		if _, err := Lex(src); err == nil {
			t.Errorf("expected lex error for %q", src)
		}
	}
}

func TestParseShapes(t *testing.T) {
	cases := map[string]string{
		`1 + 2 * 3`:                         `(+ 1 (* 2 3))`,
		`(1 + 2) * 3`:                       `(* (+ 1 2) 3)`,
		`-SUM(Sales[Amount])`:               `(- (SUM Sales[Amount]))`,
		`sum(Sales[Amount]) / [Total]`:      `(/ (SUM Sales[Amount]) [Total])`,
		`a & b & c`:                         `(& (& a b) c)`,
		`x = 1 AND NOT y > 2 OR z`:          `(OR (AND (= x 1) (NOT (> y 2))) z)`,
		`Store[Region] IN {"N", "S"}`:       `(IN Store[Region] "N" "S")`,
		`LET a = 1, b = a + 1 IN a * b`:     `(LET (a 1) (b (+ a 1)) (* a b))`,
		`CALC([Total], ALL(Store))`:         `(CALC [Total] (ALL Store))`,
		`COUNTROWS({1, 2, 3})`:              `(COUNTROWS {1 2 3})`,
		`'Sales Fact'[Qty] >= 2`:            `(>= 'Sales Fact'[Qty] 2)`,
		`BLANK()`:                           `(BLANK)`,
		`TRUE <> false`:                     `(<> TRUE FALSE)`,
		`SHIFTDATES(Date[Date], -1, MONTH)`: `(SHIFTDATES Date[Date] (- 1) MONTH)`,
		`NOT(TRUE)`:                         `(NOT TRUE)`,
	}
	for src, want := range cases {
		n, err := Parse(src)
		if err != nil {
			t.Errorf("Parse(%q): %v", src, err)
			continue
		}
		if got := n.String(); got != want {
			t.Errorf("Parse(%q) = %s, want %s", src, got, want)
		}
	}
}

func TestParseNumbers(t *testing.T) {
	n, _ := Parse("42")
	if lit := n.(*NumberLit); !lit.IsInt || lit.Int != 42 {
		t.Fatal("42 should be an int literal")
	}
	n, _ = Parse("2.5")
	if lit := n.(*NumberLit); lit.IsInt || lit.Float != 2.5 {
		t.Fatal("2.5 should be a float literal")
	}
	n, _ = Parse("99999999999999999999")
	if lit := n.(*NumberLit); lit.IsInt {
		t.Fatal("overflowing literal should become a float")
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		`1 +`:               "expected an expression",
		`SUM(Sales[Amount]`: "expected ',' or ')'",
		`1 < 2 < 3`:         "cannot be chained",
		`LET a = 1 a`:       "expected IN",
		`LET in = 1 IN 2`:   "reserved word",
		`1 2`:               "after expression",
		`x IN (1)`:          "expected '{'",
	}
	for src, frag := range cases {
		_, err := Parse(src)
		if err == nil {
			t.Errorf("Parse(%q) should fail", src)
			continue
		}
		if !strings.Contains(err.Error(), frag) {
			t.Errorf("Parse(%q) error %q does not mention %q", src, err, frag)
		}
	}
}

func TestParseDefinitions(t *testing.T) {
	defs, err := ParseDefinitions(`
		MEASURE Sales[Total] := SUM(Sales[Amount])
		COLUMN 'Product'[Band] := IF(Product[ListPrice] > 20, "High", "Low")
	`)
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 2 || defs[0].Kind != "MEASURE" || defs[1].Table != "Product" || defs[1].Name != "Band" {
		t.Fatalf("unexpected definitions: %+v", defs)
	}
}

func TestWalk(t *testing.T) {
	n, _ := Parse(`LET v = SUM(Sales[Amount]) IN CALC(v, Store[Region] = "N")`)
	var cols []string
	Walk(n, func(x Node) bool {
		if c, ok := x.(*ColumnRef); ok {
			cols = append(cols, c.String())
		}
		return true
	})
	if strings.Join(cols, ",") != "Sales[Amount],Store[Region]" {
		t.Fatalf("walk found %v", cols)
	}
}

func TestLetAndMembership(t *testing.T) {
	cases := map[string]string{
		`LET x = 1 IN {1, 2}`:                   `(LET (x 1) {1 2})`,
		`LET x = (Store[Region] IN {"N"}) IN x`: `(LET (x (IN Store[Region] "N")) x)`,
		`LET x = IF(a IN {1}, 1, 0) IN x`:       `(LET (x (IF (IN a 1) 1 0)) x)`,
		`LET x = 1 IN x IN {1}`:                 `(LET (x 1) (IN x 1))`,
	}
	for src, want := range cases {
		n, err := Parse(src)
		if err != nil {
			t.Errorf("Parse(%q): %v", src, err)
			continue
		}
		if got := n.String(); got != want {
			t.Errorf("Parse(%q) = %s, want %s", src, got, want)
		}
	}
}
