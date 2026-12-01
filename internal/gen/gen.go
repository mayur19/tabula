// Package gen builds deterministic, synthetic retail-style models.
//
// The same Config always produces byte-identical data on every platform:
// the generator uses its own SplitMix64 source and never touches the clock
// or math/rand. Nothing here is derived from real-world data; names are
// patterns such as "Product 00042" and "City 07".
package gen

import (
	"fmt"
	"hash/fnv"
	"math"

	"tabula/internal/column"
	"tabula/internal/model"
	"tabula/internal/value"
)

// Config controls the size and shape of the generated model.
type Config struct {
	Seed            uint64
	SalesRows       int
	Products        int
	Stores          int
	Customers       int
	StartYear       int
	Years           int
	OrphanRate      float64 // share of sales rows whose product key has no match
	BlankAmountRate float64 // share of sales rows with a blank Amount and Cost
}

// Default returns the configuration used by the benchmarks, scaled to the
// given number of fact rows.
func Default(rows int) Config {
	return Config{
		Seed:            20240101,
		SalesRows:       rows,
		Products:        2000,
		Stores:          200,
		Customers:       50000,
		StartYear:       2020,
		Years:           5,
		OrphanRate:      0.0001,
		BlankAmountRate: 0.001,
	}
}

// Rand is a SplitMix64 generator.
type Rand struct{ state uint64 }

// NewRand seeds a generator.
func NewRand(seed uint64) *Rand { return &Rand{state: seed} }

// Uint64 returns the next 64 random bits.
func (r *Rand) Uint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// Float returns a uniform float in [0, 1).
func (r *Rand) Float() float64 { return float64(r.Uint64()>>11) / (1 << 53) }

// Intn returns a uniform int in [0, n).
func (r *Rand) Intn(n int) int { return int(r.Uint64() % uint64(n)) }

func round2(x float64) float64 { return math.Round(x*100) / 100 }

var (
	categories = []string{"Apparel", "Books", "Electronics", "Garden", "Grocery", "Home", "Office", "Outdoor", "Sports", "Toys"}
	colors     = []string{"Black", "Blue", "Green", "Grey", "Orange", "Red", "White", "Yellow"}
	regions    = []string{"Central", "East", "North", "South", "West"}
	segments   = []string{"Consumer", "Business", "Education"}
	tiers      = []string{"Bronze", "Silver", "Gold"}
	monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
)

// Generate builds the model: Date, Product, Store, Customer and Sales, with
// relationships, a marked date table and a few starter measures.
func Generate(cfg Config) (*model.Model, error) {
	if cfg.Products <= 0 || cfg.Stores <= 0 || cfg.Customers <= 0 || cfg.Years <= 0 || cfg.SalesRows < 0 {
		return nil, fmt.Errorf("gen: invalid config %+v", cfg)
	}
	r := NewRand(cfg.Seed)
	m := model.New("retail")
	dates, firstDay, days := dateTable(cfg)
	steps := []func() (*model.Table, error){
		func() (*model.Table, error) { return dates, nil },
		func() (*model.Table, error) { return productTable(cfg, r) },
		func() (*model.Table, error) { return storeTable(cfg, r) },
		func() (*model.Table, error) { return customerTable(cfg, r) },
	}
	for _, step := range steps {
		t, err := step()
		if err != nil {
			return nil, err
		}
		if err := m.AddTable(t); err != nil {
			return nil, err
		}
	}
	prod, _ := m.Table("Product")
	priceCol, _ := prod.Column("ListPrice")
	sales, err := salesTable(cfg, r, firstDay, days, priceCol.(*column.FloatColumn).Float64s())
	if err != nil {
		return nil, err
	}
	if err := m.AddTable(sales); err != nil {
		return nil, err
	}
	rels := []model.Relationship{
		{From: model.ColumnRef{Table: "Sales", Column: "OrderDate"}, To: model.ColumnRef{Table: "Date", Column: "Date"}, Active: true},
		{From: model.ColumnRef{Table: "Sales", Column: "ShipDate"}, To: model.ColumnRef{Table: "Date", Column: "Date"}, Active: false},
		{From: model.ColumnRef{Table: "Sales", Column: "ProductKey"}, To: model.ColumnRef{Table: "Product", Column: "ProductKey"}, Active: true},
		{From: model.ColumnRef{Table: "Sales", Column: "StoreKey"}, To: model.ColumnRef{Table: "Store", Column: "StoreKey"}, Active: true},
		{From: model.ColumnRef{Table: "Sales", Column: "CustomerKey"}, To: model.ColumnRef{Table: "Customer", Column: "CustomerKey"}, Active: true},
	}
	for _, rel := range rels {
		if err := m.AddRelationship(rel); err != nil {
			return nil, err
		}
	}
	if err := m.MarkDateTable("Date", "Date"); err != nil {
		return nil, err
	}
	for _, ms := range []model.Measure{
		{Table: "Sales", Name: "Total", Expression: "SUM(Sales[Amount])"},
		{Table: "Sales", Name: "Cost", Expression: "SUM(Sales[Cost])"},
		{Table: "Sales", Name: "Qty", Expression: "SUM(Sales[Qty])"},
		{Table: "Sales", Name: "Margin", Expression: "[Total] - [Cost]"},
	} {
		if err := m.AddMeasure(ms); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func strCol(vals []string) column.Column {
	b, _ := column.NewBuilder(column.TypeString)
	for _, s := range vals {
		_ = b.Append(value.NewString(s))
	}
	return b.Build()
}

func add(t *model.Table, name string, c column.Column) error { return t.AddColumn(name, c) }

func dateTable(cfg Config) (*model.Table, int32, int) {
	first := value.DateFromYMD(cfg.StartYear, 1, 1)
	last := value.DateFromYMD(cfg.StartYear+cfg.Years, 1, 1)
	n := int(last.I - first.I)
	days := make([]int32, n)
	years := make([]int64, n)
	quarters := make([]int64, n)
	months := make([]int64, n)
	names := make([]string, n)
	dows := make([]int64, n)
	for i := 0; i < n; i++ {
		d := value.NewDate(first.I + int64(i))
		t := d.Time()
		days[i] = int32(d.I)
		years[i] = int64(t.Year())
		months[i] = int64(t.Month())
		quarters[i] = (months[i]-1)/3 + 1
		names[i] = monthNames[t.Month()-1]
		dows[i] = int64(t.Weekday())
	}
	t := model.NewTable("Date")
	_ = add(t, "Date", column.NewDateColumn(days, nil))
	_ = add(t, "Year", column.NewIntColumn(years, nil))
	_ = add(t, "Quarter", column.NewIntColumn(quarters, nil))
	_ = add(t, "Month", column.NewIntColumn(months, nil))
	_ = add(t, "MonthName", strCol(names))
	_ = add(t, "DayOfWeek", column.NewIntColumn(dows, nil))
	return t, int32(first.I), n
}

func productTable(cfg Config, r *Rand) (*model.Table, error) {
	n := cfg.Products
	keys := make([]int64, n)
	names := make([]string, n)
	cats := make([]string, n)
	subs := make([]string, n)
	cols := make([]string, n)
	prices := make([]float64, n)
	for i := 0; i < n; i++ {
		keys[i] = int64(i + 1)
		names[i] = fmt.Sprintf("Product %05d", i+1)
		c := categories[r.Intn(len(categories))]
		cats[i] = c
		subs[i] = fmt.Sprintf("%s %c", c, 'A'+rune(r.Intn(5)))
		cols[i] = colors[r.Intn(len(colors))]
		prices[i] = round2(2 + r.Float()*r.Float()*498)
	}
	t := model.NewTable("Product")
	for _, e := range []struct {
		n string
		c column.Column
	}{
		{"ProductKey", column.NewIntColumn(keys, nil)},
		{"Name", strCol(names)},
		{"Category", strCol(cats)},
		{"Subcategory", strCol(subs)},
		{"Color", strCol(cols)},
		{"ListPrice", column.NewFloatColumn(prices, nil)},
	} {
		if err := add(t, e.n, e.c); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func storeTable(cfg Config, r *Rand) (*model.Table, error) {
	n := cfg.Stores
	keys := make([]int64, n)
	names := make([]string, n)
	cities := make([]string, n)
	regs := make([]string, n)
	cityCount := n/4 + 1
	for i := 0; i < n; i++ {
		keys[i] = int64(i + 1)
		names[i] = fmt.Sprintf("Store %03d", i+1)
		city := r.Intn(cityCount)
		cities[i] = fmt.Sprintf("City %02d", city+1)
		regs[i] = regions[city%len(regions)]
	}
	t := model.NewTable("Store")
	if err := add(t, "StoreKey", column.NewIntColumn(keys, nil)); err != nil {
		return nil, err
	}
	_ = add(t, "Name", strCol(names))
	_ = add(t, "City", strCol(cities))
	_ = add(t, "Region", strCol(regs))
	return t, nil
}

func customerTable(cfg Config, r *Rand) (*model.Table, error) {
	n := cfg.Customers
	keys := make([]int64, n)
	segs := make([]string, n)
	ts := make([]string, n)
	joined := make([]int64, n)
	for i := 0; i < n; i++ {
		keys[i] = int64(i + 1)
		segs[i] = segments[r.Intn(len(segments))]
		u := r.Float()
		switch {
		case u < 0.7:
			ts[i] = tiers[0]
		case u < 0.93:
			ts[i] = tiers[1]
		default:
			ts[i] = tiers[2]
		}
		joined[i] = int64(cfg.StartYear - 5 + r.Intn(cfg.Years+5))
	}
	t := model.NewTable("Customer")
	if err := add(t, "CustomerKey", column.NewIntColumn(keys, nil)); err != nil {
		return nil, err
	}
	_ = add(t, "Segment", strCol(segs))
	_ = add(t, "Tier", strCol(ts))
	_ = add(t, "JoinYear", column.NewIntColumn(joined, nil))
	return t, nil
}

func salesTable(cfg Config, r *Rand, firstDay int32, days int, listPrices []float64) (*model.Table, error) {
	n := cfg.SalesRows
	ids := make([]int64, n)
	order := make([]int32, n)
	ship := make([]int32, n)
	prod := make([]int64, n)
	store := make([]int64, n)
	cust := make([]int64, n)
	qty := make([]int64, n)
	price := make([]float64, n)
	amount := make([]float64, n)
	cost := make([]float64, n)
	var blanks *column.Bitmap
	for i := 0; i < n; i++ {
		ids[i] = int64(i + 1)
		// Later days are slightly more likely, giving year-over-year growth.
		d := int(math.Sqrt(r.Float()) * float64(days))
		if d >= days {
			d = days - 1
		}
		order[i] = firstDay + int32(d)
		ship[i] = order[i] + int32(r.Intn(8))
		// Popular products are much more common than the long tail.
		u := r.Float()
		p := int(u*u*float64(cfg.Products)) + 1
		lp := listPrices[p-1]
		if r.Float() < cfg.OrphanRate {
			p = cfg.Products + 1 + r.Intn(10)
		}
		prod[i] = int64(p)
		store[i] = int64(r.Intn(cfg.Stores) + 1)
		cu := r.Float()
		cust[i] = int64(int(cu*cu*cu*float64(cfg.Customers)) + 1)
		q := 1 + int(-math.Log(1-r.Float())*1.5)
		if q > 20 {
			q = 20
		}
		qty[i] = int64(q)
		price[i] = round2(lp * (0.8 + 0.2*r.Float()))
		amount[i] = round2(float64(q) * price[i])
		cost[i] = round2(amount[i] * (0.4 + 0.3*r.Float()))
		if r.Float() < cfg.BlankAmountRate {
			if blanks == nil {
				blanks = column.NewBitmap(n)
			}
			blanks.Set(i)
			amount[i], cost[i] = 0, 0
		}
	}
	t := model.NewTable("Sales")
	for _, e := range []struct {
		n string
		c column.Column
	}{
		{"SaleID", column.NewIntColumn(ids, nil)},
		{"OrderDate", column.NewDateColumn(order, nil)},
		{"ShipDate", column.NewDateColumn(ship, nil)},
		{"ProductKey", column.NewIntColumn(prod, nil)},
		{"StoreKey", column.NewIntColumn(store, nil)},
		{"CustomerKey", column.NewIntColumn(cust, nil)},
		{"Qty", column.NewIntColumn(qty, nil)},
		{"UnitPrice", column.NewFloatColumn(price, nil)},
		{"Amount", column.NewFloatColumn(amount, blanks)},
		{"Cost", column.NewFloatColumn(cost, blanks)},
	} {
		if err := add(t, e.n, e.c); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// Fingerprint hashes every value of every table in order. Two models with
// the same fingerprint hold the same data.
func Fingerprint(m *model.Model) string {
	h := fnv.New64a()
	for _, t := range m.Tables() {
		h.Write([]byte(t.Name))
		for _, name := range t.ColumnNames() {
			c, _ := t.Column(name)
			h.Write([]byte{0})
			h.Write([]byte(name))
			for i := 0; i < c.Len(); i++ {
				h.Write([]byte{1})
				h.Write([]byte(c.Value(i).String()))
			}
		}
	}
	return fmt.Sprintf("%016x", h.Sum64())
}
