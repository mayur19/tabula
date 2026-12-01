// Command tabbench measures the engine against tests/bench/budgets.json.
//
//	tabbench [-budgets tests/bench/budgets.json] [-rows N] [-runs N] [-json] [-strict]
//
// Budgets only mean something at the row count written in the budgets
// file; -rows is for quick local runs and marks the report as scaled down.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"

	"tabula/internal/bench"
)

func main() {
	path := flag.String("budgets", "tests/bench/budgets.json", "budgets file")
	rows := flag.Int("rows", 0, "fact rows to generate (0 = value from the budgets file)")
	runs := flag.Int("runs", 0, "timed runs per query (0 = value from the budgets file)")
	asJSON := flag.Bool("json", false, "print the report as JSON")
	strict := flag.Bool("strict", false, "exit 1 unless every budget passes")
	flag.Parse()

	b, err := bench.ReadBudgets(*path)
	if err != nil {
		fatal(err)
	}
	if *runs > 0 {
		b.Runs = *runs
	}
	rep, err := bench.Run(b, *rows)
	if err != nil {
		fatal(err)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else {
		fmt.Printf("generated %d fact rows in %.0f ms on %d CPU(s)\n", rep.Rows, rep.GenerateMs, runtime.NumCPU())
		if rep.ScaledDown {
			fmt.Println("note: scaled-down run; budgets apply only at the row count in the budgets file")
		}
		fmt.Println()
		for _, o := range rep.Outcomes {
			measured := "-"
			if o.Status == "PASS" || o.Status == "FAIL" {
				measured = fmt.Sprintf("%.2f %s", o.Measured, o.Unit)
			}
			fmt.Printf("%-4s %-8s %-14s budget %-12s %s  [%s]\n", o.ID, o.Status, measured,
				fmt.Sprintf("%g %s", o.Budget, o.Unit), o.Title, o.Task)
			if o.Detail != "" && o.Status != "PASS" {
				fmt.Printf("              %s\n", o.Detail)
			}
		}
	}
	if *strict && !rep.Passed() {
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "tabbench:", err)
	os.Exit(2)
}
