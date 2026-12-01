package lang

import (
	"strconv"
	"strings"
)

// Node is an expression node.
type Node interface {
	Position() Pos
	// String renders the node as an S-expression; used by tests and the
	// explain output.
	String() string
}

// NumberLit is a numeric literal. IsInt is true for literals without a
// fraction or exponent that fit in an int64.
type NumberLit struct {
	At    Pos
	Text  string
	IsInt bool
	Int   int64
	Float float64
}

// StringLit is a string literal.
type StringLit struct {
	At    Pos
	Value string
}

// BoolLit is TRUE or FALSE.
type BoolLit struct {
	At    Pos
	Value bool
}

// ColumnRef is Table[Column].
type ColumnRef struct {
	At     Pos
	Table  string
	Column string
}

// MeasureRef is [Measure].
type MeasureRef struct {
	At   Pos
	Name string
}

// NameRef is a bare name: a table, a variable, or a keyword argument such as
// MONTH or BOTH. Which one is decided during binding (T-404).
type NameRef struct {
	At   Pos
	Name string
}

// Call is a function call. Name is upper-cased.
type Call struct {
	At   Pos
	Name string
	Args []Node
}

// Binary is a binary operator. Op is one of + - * / & = <> < <= > >= AND OR.
type Binary struct {
	At   Pos
	Op   string
	L, R Node
}

// Unary is a prefix operator: "-" or "NOT".
type Unary struct {
	At Pos
	Op string
	X  Node
}

// InList is "x IN { a, b, ... }".
type InList struct {
	At    Pos
	X     Node
	Items []Node
}

// TableCtor is a one-column table constructor "{ a, b, ... }".
type TableCtor struct {
	At    Pos
	Items []Node
}

// Binding is one "name = expr" inside LET.
type Binding struct {
	At   Pos
	Name string
	Expr Node
}

// Let is "LET a = x, b = y IN body".
type Let struct {
	At       Pos
	Bindings []Binding
	Body     Node
}

func (n *NumberLit) Position() Pos  { return n.At }
func (n *StringLit) Position() Pos  { return n.At }
func (n *BoolLit) Position() Pos    { return n.At }
func (n *ColumnRef) Position() Pos  { return n.At }
func (n *MeasureRef) Position() Pos { return n.At }
func (n *NameRef) Position() Pos    { return n.At }
func (n *Call) Position() Pos       { return n.At }
func (n *Binary) Position() Pos     { return n.At }
func (n *Unary) Position() Pos      { return n.At }
func (n *InList) Position() Pos     { return n.At }
func (n *TableCtor) Position() Pos  { return n.At }
func (n *Let) Position() Pos        { return n.At }

func (n *NumberLit) String() string { return n.Text }
func (n *StringLit) String() string { return strconv.Quote(n.Value) }
func (n *BoolLit) String() string {
	if n.Value {
		return "TRUE"
	}
	return "FALSE"
}
func (n *ColumnRef) String() string  { return quoteTable(n.Table) + "[" + n.Column + "]" }
func (n *MeasureRef) String() string { return "[" + n.Name + "]" }
func (n *NameRef) String() string    { return n.Name }
func (n *Call) String() string       { return "(" + n.Name + joinNodes(n.Args) + ")" }
func (n *Binary) String() string     { return "(" + n.Op + " " + n.L.String() + " " + n.R.String() + ")" }
func (n *Unary) String() string      { return "(" + n.Op + " " + n.X.String() + ")" }
func (n *InList) String() string     { return "(IN " + n.X.String() + joinNodes(n.Items) + ")" }
func (n *TableCtor) String() string  { return "{" + strings.TrimPrefix(joinNodes(n.Items), " ") + "}" }
func (n *Let) String() string {
	var b strings.Builder
	b.WriteString("(LET")
	for _, bd := range n.Bindings {
		b.WriteString(" (" + bd.Name + " " + bd.Expr.String() + ")")
	}
	b.WriteString(" " + n.Body.String() + ")")
	return b.String()
}

func joinNodes(ns []Node) string {
	var b strings.Builder
	for _, n := range ns {
		b.WriteByte(' ')
		b.WriteString(n.String())
	}
	return b.String()
}

func quoteTable(t string) string {
	for _, r := range t {
		if !isIdentPart(r) {
			return "'" + strings.ReplaceAll(t, "'", "''") + "'"
		}
	}
	return t
}

// Walk calls fn for n and every node below it, depth first. If fn returns
// false the children of that node are skipped.
func Walk(n Node, fn func(Node) bool) {
	if n == nil || !fn(n) {
		return
	}
	switch x := n.(type) {
	case *Call:
		for _, a := range x.Args {
			Walk(a, fn)
		}
	case *Binary:
		Walk(x.L, fn)
		Walk(x.R, fn)
	case *Unary:
		Walk(x.X, fn)
	case *InList:
		Walk(x.X, fn)
		for _, it := range x.Items {
			Walk(it, fn)
		}
	case *TableCtor:
		for _, it := range x.Items {
			Walk(it, fn)
		}
	case *Let:
		for _, b := range x.Bindings {
			Walk(b.Expr, fn)
		}
		Walk(x.Body, fn)
	}
}
