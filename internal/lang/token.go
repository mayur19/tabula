// Package lang implements the lexer and parser of the Tabula formula
// language (SPEC §5).
package lang

import "fmt"

// Kind classifies a token.
type Kind uint8

const (
	EOF         Kind = iota
	Ident            // Sales, SUM, LET, ...
	QuotedIdent      // 'Sales Fact'
	Bracket          // [Amount]
	Number           // 42, 3.5, 1e3
	String           // "text"
	Plus             // +
	Minus            // -
	Star             // *
	Slash            // /
	Amp              // &
	Eq               // =
	NotEq            // <>
	Lt               // <
	LtEq             // <=
	Gt               // >
	GtEq             // >=
	LParen           // (
	RParen           // )
	LBrace           // {
	RBrace           // }
	Comma            // ,
	Define           // :=
)

var kindNames = [...]string{
	EOF: "end of input", Ident: "identifier", QuotedIdent: "quoted table name",
	Bracket: "bracketed name", Number: "number", String: "string",
	Plus: "'+'", Minus: "'-'", Star: "'*'", Slash: "'/'", Amp: "'&'",
	Eq: "'='", NotEq: "'<>'", Lt: "'<'", LtEq: "'<='", Gt: "'>'", GtEq: "'>='",
	LParen: "'('", RParen: "')'", LBrace: "'{'", RBrace: "'}'", Comma: "','",
	Define: "':='",
}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return fmt.Sprintf("kind(%d)", uint8(k))
}

// Pos is a position in the source text. Line and Col are 1-based.
type Pos struct {
	Offset int
	Line   int
	Col    int
}

func (p Pos) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Col) }

// Token is one lexical token. For QuotedIdent, Bracket and String, Text is
// the decoded content without delimiters or escape doubling.
type Token struct {
	Kind Kind
	Text string
	Pos  Pos
}

// SyntaxError is returned by the lexer and parser.
type SyntaxError struct {
	Pos Pos
	Msg string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("syntax error at %s: %s", e.Pos, e.Msg) }
