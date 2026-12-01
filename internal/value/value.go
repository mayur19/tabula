// Package value defines the scalar values that flow through the engine.
//
// A Value is a small tagged struct rather than an interface so that it can
// be passed around and stored without allocating. Blank is a first-class
// value with its own rules (see SPEC §6.4).
package value

import (
	"math"
	"strconv"
	"time"
)

// Kind is the dynamic type of a Value.
type Kind uint8

const (
	Blank Kind = iota
	Int
	Float
	String
	Bool
	Date
)

func (k Kind) String() string {
	switch k {
	case Blank:
		return "blank"
	case Int:
		return "int"
	case Float:
		return "float"
	case String:
		return "string"
	case Bool:
		return "bool"
	case Date:
		return "date"
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// Value is a single scalar. Only the field that matches K is meaningful.
type Value struct {
	K Kind
	I int64   // Int; Bool as 0/1; Date as days since 1970-01-01
	F float64 // Float
	S string  // String
}

// BlankValue is the blank value.
var BlankValue = Value{}

func NewInt(i int64) Value     { return Value{K: Int, I: i} }
func NewFloat(f float64) Value { return Value{K: Float, F: f} }
func NewString(s string) Value { return Value{K: String, S: s} }
func NewDate(days int64) Value { return Value{K: Date, I: days} }

func NewBool(b bool) Value {
	if b {
		return Value{K: Bool, I: 1}
	}
	return Value{K: Bool}
}

// IsBlank reports whether v is blank.
func (v Value) IsBlank() bool { return v.K == Blank }

// IsNumeric reports whether v is an Int or a Float.
func (v Value) IsNumeric() bool { return v.K == Int || v.K == Float }

// Float64 returns v as a float64 when v is numeric.
func (v Value) Float64() (float64, bool) {
	switch v.K {
	case Int:
		return float64(v.I), true
	case Float:
		return v.F, true
	}
	return 0, false
}

// Truth returns the boolean value of a Bool.
func (v Value) Truth() bool { return v.K == Bool && v.I != 0 }

const secondsPerDay = 86400

// DateFromYMD builds a Date value from a calendar date.
func DateFromYMD(y, m, d int) Value {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return NewDate(t.Unix() / secondsPerDay)
}

// ParseDate parses an ISO-8601 calendar date (YYYY-MM-DD).
func ParseDate(s string) (Value, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return BlankValue, err
	}
	return NewDate(t.Unix() / secondsPerDay), nil
}

// Time returns the calendar date of a Date value at midnight UTC.
func (v Value) Time() time.Time {
	return time.Unix(v.I*secondsPerDay, 0).UTC()
}

// String renders v in the canonical text form used by results and tests.
func (v Value) String() string {
	switch v.K {
	case Blank:
		return ""
	case Int:
		return strconv.FormatInt(v.I, 10)
	case Float:
		if math.IsInf(v.F, 0) || math.IsNaN(v.F) {
			return strconv.FormatFloat(v.F, 'g', -1, 64)
		}
		return strconv.FormatFloat(v.F, 'f', -1, 64)
	case String:
		return v.S
	case Bool:
		if v.I != 0 {
			return "true"
		}
		return "false"
	case Date:
		return v.Time().Format("2006-01-02")
	}
	return "?"
}

// Equal reports equality as used by filters and grouping. Int and Float
// compare numerically; other kinds must match exactly.
func Equal(a, b Value) bool {
	if a.IsNumeric() && b.IsNumeric() {
		af, _ := a.Float64()
		bf, _ := b.Float64()
		return af == bf
	}
	if a.K != b.K {
		return false
	}
	switch a.K {
	case Blank:
		return true
	case String:
		return a.S == b.S
	default:
		return a.I == b.I
	}
}

func rank(k Kind) int {
	switch k {
	case Blank:
		return 0
	case Int, Float:
		return 1
	case Date:
		return 2
	case String:
		return 3
	case Bool:
		return 4
	}
	return 5
}

// Compare orders values for result sorting: blank first, then numbers,
// dates, strings and booleans. It returns -1, 0 or +1.
func Compare(a, b Value) int {
	ra, rb := rank(a.K), rank(b.K)
	if ra != rb {
		return cmpInt(int64(ra), int64(rb))
	}
	switch ra {
	case 0:
		return 0
	case 1:
		af, _ := a.Float64()
		bf, _ := b.Float64()
		switch {
		case af < bf:
			return -1
		case af > bf:
			return 1
		}
		return 0
	case 3:
		switch {
		case a.S < b.S:
			return -1
		case a.S > b.S:
			return 1
		}
		return 0
	default:
		return cmpInt(a.I, b.I)
	}
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Key returns a string suitable for use as a map key when grouping.
func (v Value) Key() string {
	if v.IsNumeric() {
		f, _ := v.Float64()
		return "n" + strconv.FormatFloat(f, 'g', -1, 64)
	}
	return strconv.Itoa(int(v.K)) + v.String()
}
