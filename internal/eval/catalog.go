package eval

// FunctionInfo describes one function of the formula language. The full
// reference is SPEC §7; Task names the work item that implements it when
// Implemented is false.
type FunctionInfo struct {
	Name        string
	Signature   string
	Task        string
	Implemented bool
}

// Catalog lists every function the language defines. Calls to names that
// are not in the catalog fail with UNKNOWN_FUNCTION; calls to catalogued
// functions that are not implemented fail with a not-implemented error
// naming the task.
var Catalog = []FunctionInfo{
	// Aggregations (SPEC §7.1)
	{"SUM", "SUM(column)", "", true},
	{"COUNT", "COUNT(column)", "", true},
	{"COUNTROWS", "COUNTROWS(table)", "", true},
	{"MIN", "MIN(column)", "", true},
	{"MAX", "MAX(column)", "", true},
	{"AVERAGE", "AVERAGE(column)", "T-518", false},
	{"DISTINCTCOUNT", "DISTINCTCOUNT(column)", "T-518", false},
	{"COUNTBLANK", "COUNTBLANK(column)", "T-518", false},

	// Iterators (SPEC §7.2)
	{"SUMX", "SUMX(table, expr)", "T-511", false},
	{"AVERAGEX", "AVERAGEX(table, expr)", "T-511", false},
	{"MINX", "MINX(table, expr)", "T-511", false},
	{"MAXX", "MAXX(table, expr)", "T-511", false},
	{"COUNTX", "COUNTX(table, expr)", "T-511", false},
	{"RANKX", "RANKX(table, expr [, order])", "T-521", false},

	// Filter context (SPEC §7.3)
	{"CALC", "CALC(expr, filter...)", "T-505", false},
	{"KEEPFILTERS", "KEEPFILTERS(filter)", "T-506", false},
	{"ALL", "ALL(table | column...)", "T-507", false},
	{"REMOVEFILTERS", "REMOVEFILTERS(table | column...)", "T-507", false},
	{"ALLEXCEPT", "ALLEXCEPT(table, column...)", "T-508", false},
	{"USEREL", "USEREL(manyColumn, oneColumn)", "T-515", false},
	{"CROSSFILTER", "CROSSFILTER(manyColumn, oneColumn, BOTH | SINGLE | NONE)", "T-516", false},
	{"ISFILTERED", "ISFILTERED(column)", "T-519", false},
	{"HASONEVALUE", "HASONEVALUE(column)", "T-519", false},
	{"SELECTEDVALUE", "SELECTEDVALUE(column [, alternate])", "T-519", false},

	// Tables (SPEC §7.4)
	{"FILTER", "FILTER(table, condition)", "T-512", false},
	{"VALUES", "VALUES(column | table)", "T-513", false},
	{"DISTINCT", "DISTINCT(column)", "T-513", false},
	{"RELATED", "RELATED(column)", "T-514", false},
	{"RELATEDTABLE", "RELATEDTABLE(table)", "T-514", false},
	{"GROUPBY", "GROUPBY(table, column..., name, expr...)", "T-520", false},
	{"ADDCOLUMNS", "ADDCOLUMNS(table, name, expr...)", "T-520", false},
	{"SELECTCOLUMNS", "SELECTCOLUMNS(table, name, expr...)", "T-520", false},
	{"TOPN", "TOPN(n, table, expr [, order])", "T-521", false},

	// Logic and blanks (SPEC §7.5)
	{"IF", "IF(cond, then [, else])", "T-413", false},
	{"SWITCH", "SWITCH(expr, value, result... [, else])", "T-413", false},
	{"COALESCE", "COALESCE(expr, expr...)", "T-413", false},
	{"ISBLANK", "ISBLANK(expr)", "T-413", false},
	{"BLANK", "BLANK()", "T-413", false},
	{"DIVIDE", "DIVIDE(num, den [, alternate])", "T-503", false},

	// Text and math (SPEC §7.6)
	{"CONCAT", "CONCAT(text, text)", "T-411", false},
	{"LEFT", "LEFT(text, n)", "T-411", false},
	{"RIGHT", "RIGHT(text, n)", "T-411", false},
	{"UPPER", "UPPER(text)", "T-411", false},
	{"LOWER", "LOWER(text)", "T-411", false},
	{"LEN", "LEN(text)", "T-411", false},
	{"FORMAT", "FORMAT(value, pattern)", "T-411", false},
	{"ROUND", "ROUND(number, digits)", "T-412", false},
	{"ABS", "ABS(number)", "T-412", false},
	{"POWER", "POWER(number, power)", "T-412", false},
	{"MOD", "MOD(number, divisor)", "T-412", false},
	{"SQRT", "SQRT(number)", "T-412", false},

	// Dates (SPEC §7.7)
	{"DATE", "DATE(year, month, day)", "T-414", false},
	{"YEAR", "YEAR(date)", "T-414", false},
	{"MONTH", "MONTH(date)", "T-414", false},
	{"DAY", "DAY(date)", "T-414", false},
	{"EOMONTH", "EOMONTH(date, months)", "T-414", false},
	{"DATEDIFF", "DATEDIFF(start, end, unit)", "T-414", false},

	// Time intelligence (SPEC §8)
	{"YEARTODATE", "YEARTODATE(dateColumn)", "T-602", false},
	{"QUARTERTODATE", "QUARTERTODATE(dateColumn)", "T-602", false},
	{"MONTHTODATE", "MONTHTODATE(dateColumn)", "T-602", false},
	{"SHIFTDATES", "SHIFTDATES(dateColumn, n, DAY | MONTH | QUARTER | YEAR)", "T-603", false},
	{"DATESBACK", "DATESBACK(dateColumn, n, DAY | MONTH | QUARTER | YEAR)", "T-604", false},
	{"SAMEPERIODLASTYEAR", "SAMEPERIODLASTYEAR(dateColumn)", "T-605", false},
	{"OPENINGBALANCE", "OPENINGBALANCE(expr, dateColumn, MONTH | QUARTER | YEAR)", "T-607", false},
	{"CLOSINGBALANCE", "CLOSINGBALANCE(expr, dateColumn, MONTH | QUARTER | YEAR)", "T-607", false},
	{"DATESBETWEEN", "DATESBETWEEN(dateColumn, start, end)", "T-608", false},
}

var catalogIndex = func() map[string]FunctionInfo {
	m := make(map[string]FunctionInfo, len(Catalog))
	for _, f := range Catalog {
		m[f.Name] = f
	}
	return m
}()

// LookupFunction returns catalog information for an upper-case name.
func LookupFunction(name string) (FunctionInfo, bool) {
	f, ok := catalogIndex[name]
	return f, ok
}
