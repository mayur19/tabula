package eval

import "fmt"

// Error codes (SPEC §6.9). Codes are stable and are what the conformance
// suite and the HTTP API report.
const (
	CodeDivZero         = "DIV0"
	CodeType            = "TYPE"
	CodeUnknownName     = "UNKNOWN_NAME"
	CodeUnknownFunction = "UNKNOWN_FUNCTION"
	CodeArgs            = "ARGS"
	CodeContext         = "CONTEXT"
	CodeCycle           = "CYCLE"
	CodeSyntax          = "SYNTAX"
	CodeNotDateTable    = "NOT_DATE_TABLE"
	CodeAmbiguous       = "AMBIGUOUS_PATH"
)

// Error is an evaluation error with a stable code.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Code + ": " + e.Msg }

func errf(code, format string, args ...any) error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}
