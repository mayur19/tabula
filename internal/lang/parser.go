package lang

import (
	"strconv"
	"strings"
)

// Parse parses a single formula expression.
//
// Grammar (SPEC §5.2):
//
//	expr     = let | or
//	let      = "LET" binding { "," binding } "IN" expr
//	binding  = IDENT "=" expr
//	or       = and { "OR" and }
//	and      = not { "AND" not }
//	not      = "NOT" not | cmp
//	cmp      = concat [ cmpop concat | "IN" "{" list "}" ]
//	concat   = add { "&" add }
//	add      = mul { ("+" | "-") mul }
//	mul      = unary { ("*" | "/") unary }
//	unary    = ("-" | "+") unary | primary
//	primary  = NUMBER | STRING | "TRUE" | "FALSE" | "(" expr ")"
//	         | "{" list "}" | call | colref | BRACKET | name
func Parse(src string) (Node, error) {
	toks, err := Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	n, err := p.expr()
	if err != nil {
		return nil, err
	}
	if t := p.cur(); t.Kind != EOF {
		return nil, p.errAt(t, "unexpected "+describe(t)+" after expression")
	}
	return n, nil
}

// Definition is one "MEASURE T[name] := expr" or "COLUMN T[name] := expr"
// statement of a definition script (SPEC §5.6).
type Definition struct {
	Kind  string // "MEASURE" or "COLUMN"
	Table string
	Name  string
	Expr  Node
}

// ParseDefinitions parses a definition script.
func ParseDefinitions(src string) ([]Definition, error) {
	toks, err := Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	var defs []Definition
	for p.cur().Kind != EOF {
		kw := p.cur()
		if !p.isKeyword("MEASURE") && !p.isKeyword("COLUMN") {
			return nil, p.errAt(kw, "expected MEASURE or COLUMN, found "+describe(kw))
		}
		p.pos++
		tt := p.cur()
		if tt.Kind != Ident && tt.Kind != QuotedIdent {
			return nil, p.errAt(tt, "expected table name, found "+describe(tt))
		}
		p.pos++
		nt := p.cur()
		if nt.Kind != Bracket {
			return nil, p.errAt(nt, "expected [name] after table, found "+describe(nt))
		}
		p.pos++
		if _, err := p.expect(Define); err != nil {
			return nil, err
		}
		e, err := p.expr()
		if err != nil {
			return nil, err
		}
		defs = append(defs, Definition{Kind: strings.ToUpper(kw.Text), Table: tt.Text, Name: nt.Text, Expr: e})
	}
	return defs, nil
}

type parser struct {
	toks []Token
	pos  int
	// inBinding is true while parsing the right-hand side of a LET binding
	// outside any brackets. There a bare IN ends the binding instead of
	// starting a membership test (SPEC §5.2.3).
	inBinding bool
}

// nested runs fn with the LET-binding restriction lifted, as happens inside
// parentheses, braces and argument lists.
func (p *parser) nested(fn func() error) error {
	saved := p.inBinding
	p.inBinding = false
	err := fn()
	p.inBinding = saved
	return err
}

func (p *parser) cur() Token { return p.toks[p.pos] }

func (p *parser) next() Token {
	t := p.toks[p.pos]
	if t.Kind != EOF {
		p.pos++
	}
	return t
}

func (p *parser) peekKind(n int) Kind {
	if p.pos+n < len(p.toks) {
		return p.toks[p.pos+n].Kind
	}
	return EOF
}

func (p *parser) isKeyword(kw string) bool {
	t := p.cur()
	return t.Kind == Ident && strings.EqualFold(t.Text, kw)
}

func (p *parser) errAt(t Token, msg string) error { return &SyntaxError{Pos: t.Pos, Msg: msg} }

func (p *parser) expect(k Kind) (Token, error) {
	t := p.cur()
	if t.Kind != k {
		return t, p.errAt(t, "expected "+k.String()+", found "+describe(t))
	}
	p.pos++
	return t, nil
}

func describe(t Token) string {
	switch t.Kind {
	case Ident, Number:
		return t.Kind.String() + " " + strconv.Quote(t.Text)
	case String, QuotedIdent, Bracket:
		return t.Kind.String() + " " + strconv.Quote(t.Text)
	}
	return t.Kind.String()
}

// reserved words cannot be used as variable names.
var reserved = map[string]bool{"LET": true, "IN": true, "AND": true, "OR": true, "NOT": true, "TRUE": true, "FALSE": true}

func (p *parser) expr() (Node, error) {
	if p.isKeyword("LET") {
		return p.let()
	}
	return p.or()
}

func (p *parser) let() (Node, error) {
	start := p.next()
	n := &Let{At: start.Pos}
	for {
		nt := p.cur()
		if nt.Kind != Ident {
			return nil, p.errAt(nt, "expected variable name, found "+describe(nt))
		}
		if reserved[strings.ToUpper(nt.Text)] {
			return nil, p.errAt(nt, "reserved word "+strconv.Quote(nt.Text)+" cannot be a variable name")
		}
		p.pos++
		if _, err := p.expect(Eq); err != nil {
			return nil, err
		}
		saved := p.inBinding
		p.inBinding = true
		e, err := p.expr()
		p.inBinding = saved
		if err != nil {
			return nil, err
		}
		n.Bindings = append(n.Bindings, Binding{At: nt.Pos, Name: nt.Text, Expr: e})
		if p.cur().Kind == Comma {
			p.pos++
			continue
		}
		break
	}
	if !p.isKeyword("IN") {
		return nil, p.errAt(p.cur(), "expected IN after LET bindings, found "+describe(p.cur()))
	}
	p.pos++
	var body Node
	err := p.nested(func() (err error) { body, err = p.expr(); return })
	if err != nil {
		return nil, err
	}
	n.Body = body
	return n, nil
}

func (p *parser) or() (Node, error) {
	l, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.isKeyword("OR") {
		t := p.next()
		r, err := p.and()
		if err != nil {
			return nil, err
		}
		l = &Binary{At: t.Pos, Op: "OR", L: l, R: r}
	}
	return l, nil
}

func (p *parser) and() (Node, error) {
	l, err := p.not()
	if err != nil {
		return nil, err
	}
	for p.isKeyword("AND") {
		t := p.next()
		r, err := p.not()
		if err != nil {
			return nil, err
		}
		l = &Binary{At: t.Pos, Op: "AND", L: l, R: r}
	}
	return l, nil
}

func (p *parser) not() (Node, error) {
	if p.isKeyword("NOT") && p.peekKind(1) != LParen {
		t := p.next()
		x, err := p.not()
		if err != nil {
			return nil, err
		}
		return &Unary{At: t.Pos, Op: "NOT", X: x}, nil
	}
	return p.cmp()
}

var cmpOps = map[Kind]string{Eq: "=", NotEq: "<>", Lt: "<", LtEq: "<=", Gt: ">", GtEq: ">="}

func (p *parser) cmp() (Node, error) {
	l, err := p.concat()
	if err != nil {
		return nil, err
	}
	if op, ok := cmpOps[p.cur().Kind]; ok {
		t := p.next()
		r, err := p.concat()
		if err != nil {
			return nil, err
		}
		if _, again := cmpOps[p.cur().Kind]; again {
			return nil, p.errAt(p.cur(), "comparison operators cannot be chained; use AND")
		}
		return &Binary{At: t.Pos, Op: op, L: l, R: r}, nil
	}
	if p.isKeyword("IN") && !p.inBinding {
		t := p.next()
		if _, err := p.expect(LBrace); err != nil {
			return nil, err
		}
		items, err := p.list(RBrace)
		if err != nil {
			return nil, err
		}
		return &InList{At: t.Pos, X: l, Items: items}, nil
	}
	return l, nil
}

func (p *parser) concat() (Node, error) {
	l, err := p.add()
	if err != nil {
		return nil, err
	}
	for p.cur().Kind == Amp {
		t := p.next()
		r, err := p.add()
		if err != nil {
			return nil, err
		}
		l = &Binary{At: t.Pos, Op: "&", L: l, R: r}
	}
	return l, nil
}

func (p *parser) add() (Node, error) {
	l, err := p.mul()
	if err != nil {
		return nil, err
	}
	for p.cur().Kind == Plus || p.cur().Kind == Minus {
		t := p.next()
		r, err := p.mul()
		if err != nil {
			return nil, err
		}
		op := "+"
		if t.Kind == Minus {
			op = "-"
		}
		l = &Binary{At: t.Pos, Op: op, L: l, R: r}
	}
	return l, nil
}

func (p *parser) mul() (Node, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.cur().Kind == Star || p.cur().Kind == Slash {
		t := p.next()
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		op := "*"
		if t.Kind == Slash {
			op = "/"
		}
		l = &Binary{At: t.Pos, Op: op, L: l, R: r}
	}
	return l, nil
}

func (p *parser) unary() (Node, error) {
	switch p.cur().Kind {
	case Minus:
		t := p.next()
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return &Unary{At: t.Pos, Op: "-", X: x}, nil
	case Plus:
		p.next()
		return p.unary()
	}
	return p.primary()
}

// list parses comma-separated expressions up to and including the closing
// token. An empty list is allowed.
func (p *parser) list(closer Kind) (items []Node, err error) {
	err = p.nested(func() error {
		items, err = p.listInner(closer)
		return err
	})
	return items, err
}

func (p *parser) listInner(closer Kind) ([]Node, error) {
	var items []Node
	if p.cur().Kind == closer {
		p.pos++
		return items, nil
	}
	for {
		e, err := p.expr()
		if err != nil {
			return nil, err
		}
		items = append(items, e)
		switch p.cur().Kind {
		case Comma:
			p.pos++
		case closer:
			p.pos++
			return items, nil
		default:
			return nil, p.errAt(p.cur(), "expected ',' or "+closer.String()+", found "+describe(p.cur()))
		}
	}
}

func (p *parser) primary() (Node, error) {
	t := p.cur()
	switch t.Kind {
	case Number:
		p.pos++
		return numberLit(t)
	case String:
		p.pos++
		return &StringLit{At: t.Pos, Value: t.Text}, nil
	case Bracket:
		p.pos++
		return &MeasureRef{At: t.Pos, Name: t.Text}, nil
	case LParen:
		p.pos++
		var e Node
		err := p.nested(func() (err error) { e, err = p.expr(); return })
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(RParen); err != nil {
			return nil, err
		}
		return e, nil
	case LBrace:
		p.pos++
		items, err := p.list(RBrace)
		if err != nil {
			return nil, err
		}
		return &TableCtor{At: t.Pos, Items: items}, nil
	case QuotedIdent:
		p.pos++
		if p.cur().Kind == Bracket {
			c := p.next()
			return &ColumnRef{At: t.Pos, Table: t.Text, Column: c.Text}, nil
		}
		return &NameRef{At: t.Pos, Name: t.Text}, nil
	case Ident:
		p.pos++
		up := strings.ToUpper(t.Text)
		switch {
		case p.cur().Kind == LParen:
			p.pos++
			args, err := p.list(RParen)
			if err != nil {
				return nil, err
			}
			return &Call{At: t.Pos, Name: up, Args: args}, nil
		case p.cur().Kind == Bracket:
			c := p.next()
			return &ColumnRef{At: t.Pos, Table: t.Text, Column: c.Text}, nil
		case up == "TRUE" || up == "FALSE":
			return &BoolLit{At: t.Pos, Value: up == "TRUE"}, nil
		case reserved[up]:
			return nil, p.errAt(t, "unexpected keyword "+up)
		}
		return &NameRef{At: t.Pos, Name: t.Text}, nil
	}
	return nil, p.errAt(t, "expected an expression, found "+describe(t))
}

func numberLit(t Token) (Node, error) {
	n := &NumberLit{At: t.Pos, Text: t.Text}
	if !strings.ContainsAny(t.Text, ".eE") {
		if i, err := strconv.ParseInt(t.Text, 10, 64); err == nil {
			n.IsInt, n.Int, n.Float = true, i, float64(i)
			return n, nil
		}
	}
	f, err := strconv.ParseFloat(t.Text, 64)
	if err != nil {
		return nil, &SyntaxError{Pos: t.Pos, Msg: "number out of range: " + t.Text}
	}
	n.Float = f
	return n, nil
}
