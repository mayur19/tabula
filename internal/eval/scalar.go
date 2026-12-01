package eval

import (
	"math"

	"tabula/internal/column"
	"tabula/internal/lang"
	"tabula/internal/model"
	"tabula/internal/notimpl"
	"tabula/internal/value"
)

// scalar evaluates an expression that must produce a single value.
func (r *run) scalar(n lang.Node, c ctx) (value.Value, error) {
	switch x := n.(type) {
	case *lang.NumberLit:
		if x.IsInt {
			return value.NewInt(x.Int), nil
		}
		return value.NewFloat(x.Float), nil
	case *lang.StringLit:
		return value.NewString(x.Value), nil
	case *lang.BoolLit:
		return value.NewBool(x.Value), nil
	case *lang.MeasureRef:
		return r.measureRef(x, c)
	case *lang.ColumnRef:
		return value.BlankValue, errf(CodeContext, "column %s used outside a row context; wrap it in an aggregation", x)
	case *lang.NameRef:
		if _, ok := r.e.m.Table(x.Name); ok {
			return value.BlankValue, errf(CodeType, "table %s used where a single value is expected", x.Name)
		}
		return value.BlankValue, errf(CodeUnknownName, "unknown name %q", x.Name)
	case *lang.Unary:
		return r.unary(x, c)
	case *lang.Binary:
		return r.binary(x, c)
	case *lang.InList:
		return value.BlankValue, notimpl.New("T-410", "IN membership test")
	case *lang.TableCtor:
		return value.BlankValue, notimpl.New("T-520", "table constructors")
	case *lang.Let:
		return value.BlankValue, notimpl.New("T-517", "LET variables")
	case *lang.Call:
		return r.call(x, c)
	}
	return value.BlankValue, errf(CodeType, "unsupported expression %s", n)
}

func (r *run) measureRef(x *lang.MeasureRef, c ctx) (value.Value, error) {
	body, err := r.measure(x.Name)
	if err != nil {
		return value.BlankValue, err
	}
	// Outside a row context a measure reference is evaluated in the
	// current filter context. Inside a row context it also performs
	// context transition (T-504); no row contexts exist yet.
	r.depth++
	defer func() { r.depth-- }()
	if r.depth > maxMeasureDepth {
		return value.BlankValue, errf(CodeCycle, "measure [%s] refers to itself", x.Name)
	}
	return r.scalar(body, c)
}

func (r *run) unary(x *lang.Unary, c ctx) (value.Value, error) {
	if x.Op == "NOT" {
		return value.BlankValue, notimpl.New("T-410", "logical operators")
	}
	v, err := r.scalar(x.X, c)
	if err != nil {
		return v, err
	}
	switch v.K {
	case value.Blank:
		return v, nil
	case value.Int:
		return value.NewInt(-v.I), nil
	case value.Float:
		return value.NewFloat(-v.F), nil
	}
	return value.BlankValue, errf(CodeType, "cannot negate a %s value", v.K)
}

func (r *run) binary(x *lang.Binary, c ctx) (value.Value, error) {
	switch x.Op {
	case "+", "-", "*", "/":
	case "&":
		return value.BlankValue, notimpl.New("T-411", "text concatenation")
	default:
		return value.BlankValue, notimpl.New("T-410", "comparison and logical operators")
	}
	l, err := r.scalar(x.L, c)
	if err != nil {
		return l, err
	}
	rv, err := r.scalar(x.R, c)
	if err != nil {
		return rv, err
	}
	return Arith(x.Op, l, rv)
}

// Arith applies an arithmetic operator using the blank rules of SPEC §6.4:
//
//   - "+" and "-": blank if both operands are blank, otherwise blank counts as 0
//   - "*": blank if either operand is blank
//   - "/": DIV0 error if the divisor is blank or zero; otherwise blank if
//     the dividend is blank
//
// Int op Int stays Int except for "/", which always yields Float.
func Arith(op string, a, b value.Value) (value.Value, error) {
	for _, v := range []value.Value{a, b} {
		if !v.IsBlank() && !v.IsNumeric() {
			return value.BlankValue, errf(CodeType, "operator %s needs numbers, got %s", op, v.K)
		}
	}
	switch op {
	case "+", "-":
		if a.IsBlank() && b.IsBlank() {
			return value.BlankValue, nil
		}
		if a.IsBlank() {
			a = value.NewInt(0)
		}
		if b.IsBlank() {
			b = value.NewInt(0)
		}
	case "*":
		if a.IsBlank() || b.IsBlank() {
			return value.BlankValue, nil
		}
	case "/":
		bf, _ := b.Float64()
		if b.IsBlank() || bf == 0 {
			return value.BlankValue, errf(CodeDivZero, "division by zero")
		}
		if a.IsBlank() {
			return value.BlankValue, nil
		}
		af, _ := a.Float64()
		return value.NewFloat(af / bf), nil
	}
	if a.K == value.Int && b.K == value.Int {
		switch op {
		case "+":
			return value.NewInt(a.I + b.I), nil
		case "-":
			return value.NewInt(a.I - b.I), nil
		default:
			return value.NewInt(a.I * b.I), nil
		}
	}
	af, _ := a.Float64()
	bf, _ := b.Float64()
	switch op {
	case "+":
		return value.NewFloat(af + bf), nil
	case "-":
		return value.NewFloat(af - bf), nil
	default:
		return value.NewFloat(af * bf), nil
	}
}

func (r *run) call(x *lang.Call, c ctx) (value.Value, error) {
	info, ok := LookupFunction(x.Name)
	if !ok {
		return value.BlankValue, errf(CodeUnknownFunction, "unknown function %s", x.Name)
	}
	if !info.Implemented {
		return value.BlankValue, notimpl.New(info.Task, "function "+x.Name)
	}
	if len(x.Args) != 1 {
		return value.BlankValue, errf(CodeArgs, "%s expects 1 argument, got %d (%s)", x.Name, len(x.Args), info.Signature)
	}
	if x.Name == "COUNTROWS" {
		return r.countRows(x.Args[0], c)
	}
	ref, ok := x.Args[0].(*lang.ColumnRef)
	if !ok {
		return value.BlankValue, errf(CodeArgs, "%s expects a column reference such as Sales[Amount], got %s", x.Name, x.Args[0])
	}
	cref := model.ColumnRef{Table: ref.Table, Column: ref.Column}
	rows, _, err := r.visible(cref.Table, c)
	if err != nil {
		return value.BlankValue, err
	}
	col, err := r.physical(cref)
	if err != nil {
		return value.BlankValue, err
	}
	switch x.Name {
	case "SUM":
		return Sum(col, rows)
	case "COUNT":
		return Count(col, rows), nil
	case "MIN":
		return MinMax(col, rows, false)
	default:
		return MinMax(col, rows, true)
	}
}

func (r *run) countRows(arg lang.Node, c ctx) (value.Value, error) {
	name, ok := arg.(*lang.NameRef)
	if !ok {
		switch a := arg.(type) {
		case *lang.Call:
			if info, known := LookupFunction(a.Name); known && !info.Implemented {
				return value.BlankValue, notimpl.New(info.Task, "table function "+a.Name)
			}
		case *lang.TableCtor:
			return value.BlankValue, notimpl.New("T-520", "table constructors")
		}
		return value.BlankValue, notimpl.New("T-513", "COUNTROWS over a table expression")
	}
	rows, t, err := r.visible(name.Name, c)
	if err != nil {
		return value.BlankValue, err
	}
	n := t.Rows()
	if rows != nil {
		n = len(rows)
	}
	if n == 0 {
		return value.BlankValue, nil
	}
	return value.NewInt(int64(n)), nil
}

// Sum adds the non-blank values of col over rows (nil rows means every
// row). The result is blank when there is nothing to add.
func Sum(col column.Column, rows []int) (value.Value, error) {
	switch cc := col.(type) {
	case *column.IntColumn:
		data := cc.Int64s()
		var s int64
		seen := false
		if rows == nil {
			for i, v := range data {
				if !cc.IsBlank(i) {
					s += v
					seen = true
				}
			}
		} else {
			for _, i := range rows {
				if !cc.IsBlank(i) {
					s += data[i]
					seen = true
				}
			}
		}
		if !seen {
			return value.BlankValue, nil
		}
		return value.NewInt(s), nil
	case *column.FloatColumn:
		data := cc.Float64s()
		s := 0.0
		seen := false
		if rows == nil {
			for i, v := range data {
				if !cc.IsBlank(i) {
					s += v
					seen = true
				}
			}
		} else {
			for _, i := range rows {
				if !cc.IsBlank(i) {
					s += data[i]
					seen = true
				}
			}
		}
		if !seen {
			return value.BlankValue, nil
		}
		return value.NewFloat(s), nil
	}
	return value.BlankValue, errf(CodeType, "SUM needs a numeric column, got %s", col.Type())
}

// Count returns the number of non-blank values, or blank if there are none.
func Count(col column.Column, rows []int) value.Value {
	n := 0
	if rows == nil {
		for i := 0; i < col.Len(); i++ {
			if !col.IsBlank(i) {
				n++
			}
		}
	} else {
		for _, i := range rows {
			if !col.IsBlank(i) {
				n++
			}
		}
	}
	if n == 0 {
		return value.BlankValue
	}
	return value.NewInt(int64(n))
}

// MinMax returns the smallest (or largest) non-blank value of a numeric or
// date column, or blank if there are none.
func MinMax(col column.Column, rows []int, max bool) (value.Value, error) {
	switch col.Type() {
	case column.TypeInt, column.TypeFloat, column.TypeDate:
	case column.TypeString:
		return value.BlankValue, notimpl.New("T-410", "MIN/MAX over text")
	default:
		return value.BlankValue, errf(CodeType, "MIN/MAX cannot use a %s column", col.Type())
	}
	best := value.BlankValue
	bestF := math.Inf(1)
	if max {
		bestF = math.Inf(-1)
	}
	visit := func(i int) {
		if col.IsBlank(i) {
			return
		}
		v := col.Value(i)
		f, ok := v.Float64()
		if !ok {
			f = float64(v.I) // dates compare by day number
		}
		if (max && f > bestF) || (!max && f < bestF) || best.IsBlank() {
			best, bestF = v, f
		}
	}
	if rows == nil {
		for i := 0; i < col.Len(); i++ {
			visit(i)
		}
	} else {
		for _, i := range rows {
			visit(i)
		}
	}
	return best, nil
}
