// Command tabgen writes a generated retail model to disk as CSV files plus
// a model.json that `tabula serve -model` can open.
//
//	tabgen -rows 1000000 -out data/retail [-seed N]
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"tabula/internal/gen"
	"tabula/internal/load"
)

func main() {
	rows := flag.Int("rows", 100000, "number of fact rows")
	seed := flag.Uint64("seed", 0, "random seed (0 = default seed)")
	out := flag.String("out", "data/retail", "output directory")
	flag.Parse()

	cfg := gen.Default(*rows)
	if *seed != 0 {
		cfg.Seed = *seed
	}
	start := time.Now()
	m, err := gen.Generate(cfg)
	if err != nil {
		fatal(err)
	}
	if err := load.SaveModel(m, *out); err != nil {
		fatal(err)
	}
	fmt.Printf("wrote %d fact rows to %s in %s (fingerprint %s)\n", *rows, *out, time.Since(start).Round(time.Millisecond), gen.Fingerprint(m))
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "tabgen:", err)
	os.Exit(1)
}
