// Package column implements the in-memory column store.
//
// Today every column uses its simplest layout: integers and floats are
// stored plainly, dates as 32-bit day numbers, and strings through a
// per-column dictionary. The compressed encodings described in SPEC §3
// (value encoding, bit-packing, run-length encoding, segments) are tracked
// as tasks T-101 to T-118.
package column

import (
	"fmt"

	"tabula/internal/notimpl"
	"tabula/internal/value"
)

// Type is the declared storage type of a column.
type Type uint8

const (
	TypeInt Type = iota + 1
	TypeFloat
	TypeString
	TypeDate
	TypeBool
)

func (t Type) String() string {
	switch t {
	case TypeInt:
		return "int"
	case TypeFloat:
		return "float"
	case TypeString:
		return "string"
	case TypeDate:
		return "date"
	case TypeBool:
		return "bool"
	}
	return fmt.Sprintf("type(%d)", uint8(t))
}

// ParseType parses a type name as used in model files.
func ParseType(s string) (Type, error) {
	switch s {
	case "int":
		return TypeInt, nil
	case "float":
		return TypeFloat, nil
	case "string":
		return TypeString, nil
	case "date":
		return TypeDate, nil
	case "bool":
		return TypeBool, nil
	}
	return 0, fmt.Errorf("unknown column type %q", s)
}

// Column is a read-only, fully materialised column.
type Column interface {
	Type() Type
	Len() int
	Value(i int) value.Value
	IsBlank(i int) bool
	// MemBytes estimates the memory held by the column as stored.
	MemBytes() int
	// RawBytes is the size of the same data in a naive layout (8 bytes per
	// number, 4 per date, string bytes plus a 4-byte length per row). The
	// ratio RawBytes/MemBytes is the compression ratio of SPEC §3.6.
	RawBytes() int
}

// IntColumn stores 64-bit integers without compression.
type IntColumn struct {
	data   []int64
	blanks *Bitmap
}

// NewIntColumn wraps data. blanks may be nil when no value is blank.
func NewIntColumn(data []int64, blanks *Bitmap) *IntColumn {
	return &IntColumn{data: data, blanks: blanks}
}

func (c *IntColumn) Type() Type         { return TypeInt }
func (c *IntColumn) Len() int           { return len(c.data) }
func (c *IntColumn) IsBlank(i int) bool { return c.blanks.get(i) }
func (c *IntColumn) Int64s() []int64    { return c.data }
func (c *IntColumn) MemBytes() int      { return 8*len(c.data) + c.blanks.MemBytes() }
func (c *IntColumn) RawBytes() int      { return 8 * len(c.data) }

func (c *IntColumn) Value(i int) value.Value {
	if c.blanks.get(i) {
		return value.BlankValue
	}
	return value.NewInt(c.data[i])
}

// FloatColumn stores float64 values without compression.
type FloatColumn struct {
	data   []float64
	blanks *Bitmap
}

// NewFloatColumn wraps data. blanks may be nil.
func NewFloatColumn(data []float64, blanks *Bitmap) *FloatColumn {
	return &FloatColumn{data: data, blanks: blanks}
}

func (c *FloatColumn) Type() Type          { return TypeFloat }
func (c *FloatColumn) Len() int            { return len(c.data) }
func (c *FloatColumn) IsBlank(i int) bool  { return c.blanks.get(i) }
func (c *FloatColumn) Float64s() []float64 { return c.data }
func (c *FloatColumn) MemBytes() int       { return 8*len(c.data) + c.blanks.MemBytes() }
func (c *FloatColumn) RawBytes() int       { return 8 * len(c.data) }

func (c *FloatColumn) Value(i int) value.Value {
	if c.blanks.get(i) {
		return value.BlankValue
	}
	return value.NewFloat(c.data[i])
}

// DateColumn stores dates as days since 1970-01-01 in 32 bits.
type DateColumn struct {
	days   []int32
	blanks *Bitmap
}

// NewDateColumn wraps days. blanks may be nil.
func NewDateColumn(days []int32, blanks *Bitmap) *DateColumn {
	return &DateColumn{days: days, blanks: blanks}
}

func (c *DateColumn) Type() Type         { return TypeDate }
func (c *DateColumn) Len() int           { return len(c.days) }
func (c *DateColumn) IsBlank(i int) bool { return c.blanks.get(i) }
func (c *DateColumn) Days() []int32      { return c.days }
func (c *DateColumn) MemBytes() int      { return 4*len(c.days) + c.blanks.MemBytes() }
func (c *DateColumn) RawBytes() int      { return 4 * len(c.days) }

func (c *DateColumn) Value(i int) value.Value {
	if c.blanks.get(i) {
		return value.BlankValue
	}
	return value.NewDate(int64(c.days[i]))
}

// StringColumn stores strings as 32-bit codes into a dictionary. Code 0 is
// reserved for blank.
type StringColumn struct {
	dict  *Dictionary
	codes []uint32
	raw   int
}

func (c *StringColumn) Type() Type         { return TypeString }
func (c *StringColumn) Len() int           { return len(c.codes) }
func (c *StringColumn) IsBlank(i int) bool { return c.codes[i] == 0 }
func (c *StringColumn) Codes() []uint32    { return c.codes }
func (c *StringColumn) Dict() *Dictionary  { return c.dict }
func (c *StringColumn) MemBytes() int      { return 4*len(c.codes) + c.dict.MemBytes() }
func (c *StringColumn) RawBytes() int      { return c.raw }
func (c *StringColumn) Cardinality() int   { return c.dict.Len() - 1 }

func (c *StringColumn) Value(i int) value.Value {
	code := c.codes[i]
	if code == 0 {
		return value.BlankValue
	}
	return value.NewString(c.dict.values[code])
}

// Dictionary maps strings to dense codes in insertion order. Sorted
// dictionaries and cross-segment merging are task T-105.
type Dictionary struct {
	values []string
	index  map[string]uint32
}

func newDictionary() *Dictionary {
	return &Dictionary{values: []string{""}, index: map[string]uint32{}}
}

// Code returns the code for s, if present.
func (d *Dictionary) Code(s string) (uint32, bool) {
	c, ok := d.index[s]
	return c, ok
}

// Value returns the string for a code (code 0 is blank and returns "").
func (d *Dictionary) Value(code uint32) string { return d.values[code] }

// Len returns the number of slots including the blank slot.
func (d *Dictionary) Len() int { return len(d.values) }

func (d *Dictionary) add(s string) uint32 {
	if c, ok := d.index[s]; ok {
		return c
	}
	c := uint32(len(d.values))
	d.values = append(d.values, s)
	d.index[s] = c
	return c
}

// MemBytes estimates dictionary memory: string bytes, a 16-byte header per
// entry and roughly 24 bytes per hash-map slot.
func (d *Dictionary) MemBytes() int {
	n := 0
	for _, s := range d.values {
		n += len(s) + 16
	}
	return n + 24*len(d.index)
}

// Builder accumulates values for one column.
type Builder interface {
	Append(v value.Value) error
	AppendBlank()
	Len() int
	Build() Column
}

// NewBuilder returns a builder for the given type.
func NewBuilder(t Type) (Builder, error) {
	switch t {
	case TypeInt:
		return &intBuilder{}, nil
	case TypeFloat:
		return &floatBuilder{}, nil
	case TypeDate:
		return &dateBuilder{}, nil
	case TypeString:
		return &stringBuilder{dict: newDictionary()}, nil
	case TypeBool:
		return nil, notimpl.New("T-109", "boolean columns")
	}
	return nil, fmt.Errorf("unknown column type %v", t)
}

type blankList []int

func (b blankList) bitmap(n int) *Bitmap {
	if len(b) == 0 {
		return nil
	}
	bm := NewBitmap(n)
	for _, i := range b {
		bm.Set(i)
	}
	return bm
}

func mismatch(t Type, v value.Value) error {
	return fmt.Errorf("cannot store %s value in %s column", v.K, t)
}

type intBuilder struct {
	data   []int64
	blanks blankList
}

func (b *intBuilder) Len() int { return len(b.data) }
func (b *intBuilder) AppendBlank() {
	b.blanks = append(b.blanks, len(b.data))
	b.data = append(b.data, 0)
}
func (b *intBuilder) Append(v value.Value) error {
	switch v.K {
	case value.Blank:
		b.AppendBlank()
	case value.Int:
		b.data = append(b.data, v.I)
	default:
		return mismatch(TypeInt, v)
	}
	return nil
}
func (b *intBuilder) Build() Column {
	return NewIntColumn(b.data, b.blanks.bitmap(len(b.data)))
}

type floatBuilder struct {
	data   []float64
	blanks blankList
}

func (b *floatBuilder) Len() int { return len(b.data) }
func (b *floatBuilder) AppendBlank() {
	b.blanks = append(b.blanks, len(b.data))
	b.data = append(b.data, 0)
}
func (b *floatBuilder) Append(v value.Value) error {
	switch v.K {
	case value.Blank:
		b.AppendBlank()
	case value.Int:
		b.data = append(b.data, float64(v.I))
	case value.Float:
		b.data = append(b.data, v.F)
	default:
		return mismatch(TypeFloat, v)
	}
	return nil
}
func (b *floatBuilder) Build() Column {
	return NewFloatColumn(b.data, b.blanks.bitmap(len(b.data)))
}

type dateBuilder struct {
	days   []int32
	blanks blankList
}

func (b *dateBuilder) Len() int { return len(b.days) }
func (b *dateBuilder) AppendBlank() {
	b.blanks = append(b.blanks, len(b.days))
	b.days = append(b.days, 0)
}
func (b *dateBuilder) Append(v value.Value) error {
	switch v.K {
	case value.Blank:
		b.AppendBlank()
	case value.Date:
		b.days = append(b.days, int32(v.I))
	default:
		return mismatch(TypeDate, v)
	}
	return nil
}
func (b *dateBuilder) Build() Column {
	return NewDateColumn(b.days, b.blanks.bitmap(len(b.days)))
}

type stringBuilder struct {
	dict  *Dictionary
	codes []uint32
	raw   int
}

func (b *stringBuilder) Len() int { return len(b.codes) }
func (b *stringBuilder) AppendBlank() {
	b.codes = append(b.codes, 0)
	b.raw += 4
}
func (b *stringBuilder) Append(v value.Value) error {
	switch v.K {
	case value.Blank:
		b.AppendBlank()
	case value.String:
		if v.S == "" {
			b.AppendBlank()
			return nil
		}
		b.codes = append(b.codes, b.dict.add(v.S))
		b.raw += 4 + len(v.S)
	default:
		return mismatch(TypeString, v)
	}
	return nil
}
func (b *stringBuilder) Build() Column {
	return &StringColumn{dict: b.dict, codes: b.codes, raw: b.raw}
}
