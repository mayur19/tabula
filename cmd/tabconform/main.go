// Command tabconform runs a conformance suite and prints the score.
//
//	tabconform [-suite tests/conformance/mini] [-only AREA|ID-PREFIX,...] [-v] [-json]
//
// The exit status is 0 even when cases fail, so the score can be tracked
// over time; pass -strict to exit 1 when anything other than a pass occurs.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"tabula/internal/conformance"
	"tabula/internal/eval"
)

func main() {
	suiteDir := flag.String("suite", "tests/conformance/mini", "suite directory")
	only := flag.String("only", "", "comma-separated areas or case-id prefixes to run")
	verbose := flag.Bool("v", false, "print every case")
	asJSON := flag.Bool("json", false, "print the report as JSON")
	strict := flag.Bool("strict", false, "exit 1 unless every selected case passes")
	flag.Parse()

	s, err := conformance.Load(*suiteDir)
	if err != nil {
		fatal(err)
	}
	m, err := s.LoadModel()
	if err != nil {
		fatal(err)
	}
	rep := conformance.Run(s, eval.New(m), *only)

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fatal(err)
		}
	} else {
		printText(rep, *verbose)
	}
	if *strict && rep.Counts[conformance.Pass] != rep.Total {
		os.Exit(1)
	}
}

func printText(rep *conformance.Report, verbose bool) {
	if verbose {
		for _, r := range rep.Results {
			line := fmt.Sprintf("%-8s %-16s %s", r.ID, r.Status, r.Title)
			if r.Status != conformance.Pass && r.Detail != "" {
				line += "\n         " + r.Detail
			}
			fmt.Println(line)
		}
		fmt.Println()
	}
	fmt.Printf("suite %s\n", rep.Suite)
	for _, a := range rep.Areas() {
		p := rep.ByArea[a]
		fmt.Printf("  %-14s %3d / %3d\n", a, p[0], p[1])
	}
	fmt.Printf("\nPASS %d / %d   (fail %d, not implemented %d, error %d)\n",
		rep.Counts[conformance.Pass], rep.Total, rep.Counts[conformance.Fail],
		rep.Counts[conformance.NotImplemented], rep.Counts[conformance.Error])
	if pending := rep.PendingTasks(); len(pending) > 0 {
		fmt.Print("\nmost blocking tasks:")
		for i, t := range pending {
			if i == 8 {
				break
			}
			fmt.Printf(" %s(%d)", t.Task, t.Cases)
		}
		fmt.Println()
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "tabconform:", err)
	os.Exit(2)
}
