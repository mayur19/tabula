// Command tabula serves a model over HTTP or runs one-off queries.
//
//	tabula serve -model tests/conformance/mini/model.json [-addr :8080] [-web web]
//	tabula serve -generate 1000000
//	tabula query -model path/model.json -e "SUM(Sales[Amount])" [-by "Sales[StoreKey]"] [-where "Sales[Qty]=2"]
//	tabula info  -model path/model.json
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"tabula/internal/api"
	"tabula/internal/eval"
	"tabula/internal/gen"
	"tabula/internal/load"
	"tabula/internal/model"
	"tabula/internal/value"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "query":
		err = query(os.Args[2:])
	case "info":
		err = info(os.Args[2:])
	case "-h", "--help", "help":
		usage()
		return
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tabula:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  tabula serve -model FILE | -generate ROWS  [-addr :8080] [-web web]
  tabula query -model FILE -e EXPR [-by COL[,COL]] [-where COL=VALUE[|VALUE]]...
  tabula info  -model FILE`)
}

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ";") }
func (m *multiFlag) Set(s string) error { *m = append(*m, s); return nil }

func openModel(path string, rows int) (*model.Model, error) {
	switch {
	case path != "":
		return load.LoadModel(path)
	case rows > 0:
		return gen.Generate(gen.Default(rows))
	}
	return nil, errors.New("either -model or -generate is required")
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	path := fs.String("model", "", "model.json to load")
	rows := fs.Int("generate", 0, "serve a generated model with this many fact rows")
	addr := fs.String("addr", "127.0.0.1:8080", "listen address")
	web := fs.String("web", "web", "directory with the canvas files")
	_ = fs.Parse(args)
	start := time.Now()
	m, err := openModel(*path, *rows)
	if err != nil {
		return err
	}
	logger := log.New(os.Stderr, "tabula ", log.LstdFlags)
	logger.Printf("model %q ready in %s", m.Name, time.Since(start).Round(time.Millisecond))
	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.New(eval.New(m), *web, logger).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	logger.Printf("listening on http://%s", *addr)
	return srv.ListenAndServe()
}

func query(args []string) error {
	fs := flag.NewFlagSet("query", flag.ExitOnError)
	path := fs.String("model", "", "model.json to load")
	rows := fs.Int("generate", 0, "query a generated model with this many fact rows")
	expr := fs.String("e", "", "expression to evaluate")
	by := fs.String("by", "", "comma-separated group-by columns")
	var where multiFlag
	fs.Var(&where, "where", "filter COL=VALUE or COL=V1|V2 (repeatable)")
	_ = fs.Parse(args)
	if *expr == "" {
		return errors.New("-e is required")
	}
	m, err := openModel(*path, *rows)
	if err != nil {
		return err
	}
	q := eval.Query{Evaluate: *expr}
	if *by != "" {
		for _, s := range strings.Split(*by, ",") {
			ref, err := model.ParseColumnRef(s)
			if err != nil {
				return err
			}
			q.GroupBy = append(q.GroupBy, ref)
		}
	}
	for _, w := range where {
		f, err := parseWhere(m, w)
		if err != nil {
			return err
		}
		q.Filters = append(q.Filters, f)
	}
	start := time.Now()
	res, err := eval.New(m).Run(q)
	if err != nil {
		return err
	}
	for _, row := range res.Rows {
		parts := make([]string, 0, len(row.Keys)+1)
		for _, k := range row.Keys {
			parts = append(parts, display(k))
		}
		parts = append(parts, display(row.Value))
		fmt.Println(strings.Join(parts, "\t"))
	}
	fmt.Fprintf(os.Stderr, "%d row(s) in %s\n", len(res.Rows), time.Since(start).Round(time.Microsecond))
	return nil
}

func parseWhere(m *model.Model, s string) (eval.Filter, error) {
	i := strings.LastIndex(s, "]=")
	if i < 0 {
		return eval.Filter{}, fmt.Errorf("filter %q: want COL=VALUE", s)
	}
	ref, err := model.ParseColumnRef(s[:i+1])
	if err != nil {
		return eval.Filter{}, err
	}
	col, err := m.Column(ref)
	if err != nil {
		return eval.Filter{}, err
	}
	f := eval.Filter{Column: ref}
	for _, part := range strings.Split(s[i+2:], "|") {
		v, err := eval.ParseFilterValue(col.Type(), part)
		if err != nil {
			return eval.Filter{}, fmt.Errorf("filter %q: %w", s, err)
		}
		f.Values = append(f.Values, v)
	}
	return f, nil
}

func display(v value.Value) string {
	if v.IsBlank() {
		return "(blank)"
	}
	return v.String()
}

func info(args []string) error {
	fs := flag.NewFlagSet("info", flag.ExitOnError)
	path := fs.String("model", "", "model.json to load")
	rows := fs.Int("generate", 0, "describe a generated model with this many fact rows")
	_ = fs.Parse(args)
	m, err := openModel(*path, *rows)
	if err != nil {
		return err
	}
	fmt.Printf("model %s\n", m.Name)
	for _, t := range m.Tables() {
		fmt.Printf("  %-10s %10d rows  %8.1f KiB\n", t.Name, t.Rows(), float64(t.MemBytes())/1024)
		for _, n := range t.ColumnNames() {
			c, _ := t.Column(n)
			fmt.Printf("      %-14s %s\n", n, c.Type())
		}
	}
	for _, r := range m.Relationships {
		fmt.Printf("  %s\n", r)
	}
	if m.DateTable != "" {
		fmt.Printf("  date table: %s[%s]\n", m.DateTable, m.DateColumn)
	}
	for _, ms := range m.Measures {
		fmt.Printf("  [%s] := %s\n", ms.Name, ms.Expression)
	}
	fmt.Printf("  compression ratio %.2fx\n", float64(m.RawBytes())/float64(m.MemBytes()))
	return nil
}
