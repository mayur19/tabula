package lang

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Lex splits src into tokens. The final token is always EOF.
func Lex(src string) ([]Token, error) {
	lx := &lexer{src: src, line: 1, col: 1}
	var toks []Token
	for {
		t, err := lx.next()
		if err != nil {
			return nil, err
		}
		toks = append(toks, t)
		if t.Kind == EOF {
			return toks, nil
		}
	}
}

type lexer struct {
	src  string
	off  int
	line int
	col  int
}

func (l *lexer) pos() Pos { return Pos{Offset: l.off, Line: l.line, Col: l.col} }

func (l *lexer) peek(n int) byte {
	if l.off+n < len(l.src) {
		return l.src[l.off+n]
	}
	return 0
}

func (l *lexer) advance() rune {
	r, size := utf8.DecodeRuneInString(l.src[l.off:])
	l.off += size
	if r == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return r
}

func (l *lexer) errf(p Pos, msg string) error { return &SyntaxError{Pos: p, Msg: msg} }

func (l *lexer) skipSpaceAndComments() error {
	for l.off < len(l.src) {
		c := l.src[l.off]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			l.advance()
		case c == '-' && l.peek(1) == '-', c == '/' && l.peek(1) == '/':
			for l.off < len(l.src) && l.src[l.off] != '\n' {
				l.advance()
			}
		case c == '/' && l.peek(1) == '*':
			start := l.pos()
			l.advance()
			l.advance()
			for {
				if l.off >= len(l.src) {
					return l.errf(start, "unterminated block comment")
				}
				if l.src[l.off] == '*' && l.peek(1) == '/' {
					l.advance()
					l.advance()
					break
				}
				l.advance()
			}
		default:
			return nil
		}
	}
	return nil
}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isIdentPart(r rune) bool {
	return r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func (l *lexer) next() (Token, error) {
	if err := l.skipSpaceAndComments(); err != nil {
		return Token{}, err
	}
	p := l.pos()
	if l.off >= len(l.src) {
		return Token{Kind: EOF, Pos: p}, nil
	}
	c := l.src[l.off]
	r, _ := utf8.DecodeRuneInString(l.src[l.off:])
	switch {
	case isIdentStart(r):
		start := l.off
		for l.off < len(l.src) {
			r, _ := utf8.DecodeRuneInString(l.src[l.off:])
			if !isIdentPart(r) {
				break
			}
			l.advance()
		}
		return Token{Kind: Ident, Text: l.src[start:l.off], Pos: p}, nil
	case c >= '0' && c <= '9' || c == '.' && l.peek(1) >= '0' && l.peek(1) <= '9':
		return l.number(p)
	case c == '"':
		s, err := l.delimited('"', p, "string")
		return Token{Kind: String, Text: s, Pos: p}, err
	case c == '\'':
		s, err := l.delimited('\'', p, "quoted table name")
		if err == nil && s == "" {
			err = l.errf(p, "empty table name")
		}
		return Token{Kind: QuotedIdent, Text: s, Pos: p}, err
	case c == '[':
		return l.bracket(p)
	}
	l.advance()
	two := func(next byte, k2, k1 Kind) Token {
		if l.off < len(l.src) && l.src[l.off] == next {
			l.advance()
			return Token{Kind: k2, Pos: p}
		}
		return Token{Kind: k1, Pos: p}
	}
	switch c {
	case '+':
		return Token{Kind: Plus, Pos: p}, nil
	case '-':
		return Token{Kind: Minus, Pos: p}, nil
	case '*':
		return Token{Kind: Star, Pos: p}, nil
	case '/':
		return Token{Kind: Slash, Pos: p}, nil
	case '&':
		return Token{Kind: Amp, Pos: p}, nil
	case '=':
		return Token{Kind: Eq, Pos: p}, nil
	case '(':
		return Token{Kind: LParen, Pos: p}, nil
	case ')':
		return Token{Kind: RParen, Pos: p}, nil
	case '{':
		return Token{Kind: LBrace, Pos: p}, nil
	case '}':
		return Token{Kind: RBrace, Pos: p}, nil
	case ',':
		return Token{Kind: Comma, Pos: p}, nil
	case '>':
		return two('=', GtEq, Gt), nil
	case '<':
		if l.off < len(l.src) && l.src[l.off] == '>' {
			l.advance()
			return Token{Kind: NotEq, Pos: p}, nil
		}
		return two('=', LtEq, Lt), nil
	case ':':
		if l.off < len(l.src) && l.src[l.off] == '=' {
			l.advance()
			return Token{Kind: Define, Pos: p}, nil
		}
	}
	return Token{}, l.errf(p, "unexpected character "+quoteRune(r))
}

func quoteRune(r rune) string { return "'" + string(r) + "'" }

func (l *lexer) number(p Pos) (Token, error) {
	start := l.off
	digits := func() int {
		n := 0
		for l.off < len(l.src) && l.src[l.off] >= '0' && l.src[l.off] <= '9' {
			l.advance()
			n++
		}
		return n
	}
	digits()
	if l.off < len(l.src) && l.src[l.off] == '.' {
		l.advance()
		digits()
	}
	if l.off < len(l.src) && (l.src[l.off] == 'e' || l.src[l.off] == 'E') {
		l.advance()
		if l.off < len(l.src) && (l.src[l.off] == '+' || l.src[l.off] == '-') {
			l.advance()
		}
		if digits() == 0 {
			return Token{}, l.errf(p, "malformed exponent in number")
		}
	}
	if l.off < len(l.src) {
		r, _ := utf8.DecodeRuneInString(l.src[l.off:])
		if isIdentStart(r) {
			return Token{}, l.errf(p, "identifier cannot start with a digit")
		}
	}
	return Token{Kind: Number, Text: l.src[start:l.off], Pos: p}, nil
}

// delimited reads text between quote characters; a doubled quote is an
// escaped quote.
func (l *lexer) delimited(q byte, p Pos, what string) (string, error) {
	l.advance()
	var b strings.Builder
	for {
		if l.off >= len(l.src) {
			return "", l.errf(p, "unterminated "+what)
		}
		c := l.src[l.off]
		if c == q {
			l.advance()
			if l.off < len(l.src) && l.src[l.off] == q {
				l.advance()
				b.WriteByte(q)
				continue
			}
			return b.String(), nil
		}
		if c == '\n' && q == '\'' {
			return "", l.errf(p, "newline in "+what)
		}
		b.WriteRune(l.advance())
	}
}

func (l *lexer) bracket(p Pos) (Token, error) {
	l.advance()
	var b strings.Builder
	for {
		if l.off >= len(l.src) {
			return Token{}, l.errf(p, "unterminated bracketed name")
		}
		c := l.src[l.off]
		if c == ']' {
			l.advance()
			if l.off < len(l.src) && l.src[l.off] == ']' {
				l.advance()
				b.WriteByte(']')
				continue
			}
			break
		}
		if c == '\n' {
			return Token{}, l.errf(p, "newline in bracketed name")
		}
		b.WriteRune(l.advance())
	}
	name := strings.TrimSpace(b.String())
	if name == "" {
		return Token{}, l.errf(p, "empty bracketed name")
	}
	return Token{Kind: Bracket, Text: name, Pos: p}, nil
}
