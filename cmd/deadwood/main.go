// Deadwood for Meta Ads: cut the ads that spend money and produce nothing.
//
// Deadwood is a local command-line tool. You export a CSV from Meta Ads
// Manager, run Deadwood on your own machine, and get a cut list: which
// ads to pause, which to trim, and which winners deserve the freed
// budget. There is no website, no account, and no upload. Your client
// data never leaves your computer, and Deadwood never touches your ad
// account.
//
// Usage:
//
//	deadwood analyze export.csv --target-cpl 25
//	deadwood analyze export.csv --target-cpa 40 --html report.html --cut-sheet actions.csv
//	deadwood demo --target-cpl 25 --html report.html
//	deadwood version
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/analysis"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/csvinput"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/model"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/report"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/sample"
)

const version = "0.2.0"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		return
	}
	switch args[0] {
	case "analyze", "analyse", "check":
		os.Exit(runAnalyze(args[1:], ""))
	case "demo":
		os.Exit(runAnalyze(args[1:], sample.CSV))
	case "version", "-v", "--version":
		fmt.Println("deadwood", version)
	case "help", "-h", "--help":
		usage()
	default:
		// deadwood export.csv is shorthand for analyze.
		if strings.HasSuffix(strings.ToLower(args[0]), ".csv") {
			os.Exit(runAnalyze(args, ""))
		}
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Print(`Deadwood for Meta Ads ` + version + `
Cut the ads that spend money and produce nothing. Runs entirely on your machine.

Usage:
  deadwood analyze <export.csv> [flags]
  deadwood demo [flags]                 try it on built-in sample data
  deadwood version

Flags:
  --target-cpl 25        what one lead may cost (or --target-cpa for purchases)
  --currency USD         currency for money formatting (default USD)
  --html report.html     also write a self-contained HTML report to open locally
  --cut-sheet acts.csv   also write the decisions as a CSV cut sheet
  --json report.json     also write the full report as JSON
  --results-column NAME  exact results column to use when the export has several
  --deadwood-x 2         zero-result spend, as a multiple of target, that counts as deadwood
  --expensive-x 1.8      cost-per-result multiple of target that counts as a trim
  --max-deadwood-pct 10  exit 1 if deadwood exceeds this % of spend (for scripts/CI)
  --lag-days 3           conversion-lag window: judge zero-result ads on spend
                         older than this many days (needs Breakdown by Day)

Exporting from Meta: Ads Manager -> Ads tab -> Columns: include Amount spent,
Impressions, Link clicks, Frequency, Results -> Breakdown by Day (optional,
enables fatigue checks) -> Export table data as CSV.
Full walkthrough: docs/exporting-from-meta.md
`)
}

func runAnalyze(args []string, embeddedSample string) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	targetCPL := fs.Float64("target-cpl", 0, "target cost per lead")
	targetCPA := fs.Float64("target-cpa", 0, "target cost per purchase")
	targetCost := fs.Float64("target-cost", 0, "target cost per result")
	currency := fs.String("currency", "USD", "currency code")
	htmlPath := fs.String("html", "", "write HTML report to this file")
	cutSheetPath := fs.String("cut-sheet", "", "write CSV cut sheet to this file")
	jsonPath := fs.String("json", "", "write JSON report to this file")
	resultsColumn := fs.String("results-column", "", "exact results column header")
	deadwoodX := fs.Float64("deadwood-x", 2, "deadwood spend multiple of target")
	expensiveX := fs.Float64("expensive-x", 1.8, "expensive cost-per-result multiple of target")
	maxDeadwoodPct := fs.Float64("max-deadwood-pct", -1, "fail if deadwood exceeds this percent of spend")
	lagDays := fs.Int("lag-days", 0, "conversion-lag window in days")
	if err := fs.Parse(reorderArgs(args)); err != nil {
		return 2
	}
	if *lagDays < 0 {
		fmt.Fprintln(os.Stderr, "error: --lag-days cannot be negative")
		return 2
	}

	target := *targetCost
	if *targetCPL > 0 {
		target = *targetCPL
	}
	if *targetCPA > 0 {
		target = *targetCPA
	}

	var input io.Reader
	sourceName := "built-in sample data"
	if embeddedSample != "" {
		input = strings.NewReader(embeddedSample)
		if target == 0 {
			target = 25 // the sample account's economics
		}
	} else {
		if fs.NArg() < 1 {
			fmt.Fprintln(os.Stderr, "error: give me a CSV export, e.g. deadwood analyze export.csv --target-cpl 25")
			fmt.Fprintln(os.Stderr, "No export handy? Run: deadwood demo")
			return 2
		}
		sourceName = fs.Arg(0)
		file, err := os.Open(sourceName)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error: cannot open export:", err)
			return 1
		}
		defer file.Close()
		input = file
	}

	rows, err := csvinput.Parse(input, csvinput.Options{ResultsColumn: *resultsColumn})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	cfg := model.Config{
		TargetCostPerResult: target,
		Currency:            *currency,
		DeadwoodMultiplier:  *deadwoodX,
		ExpensiveMultiplier: *expensiveX,
		LagDays:             *lagDays,
	}
	rep := analysis.Analyze(rows, sourceName, cfg)
	report.WriteTerminal(os.Stdout, rep)

	if *htmlPath != "" {
		if err := writeFile(*htmlPath, func(w io.Writer) error {
			return report.WriteHTML(w, rep)
		}); err != nil {
			fmt.Fprintln(os.Stderr, "error: writing HTML report:", err)
			return 1
		}
		fmt.Printf("\nHTML report: %s (open it in your browser, it works offline)\n", *htmlPath)
	}
	if *cutSheetPath != "" {
		if err := writeFile(*cutSheetPath, func(w io.Writer) error {
			return report.WriteCutSheet(w, rep)
		}); err != nil {
			fmt.Fprintln(os.Stderr, "error: writing cut sheet:", err)
			return 1
		}
		fmt.Printf("Cut sheet:   %s\n", *cutSheetPath)
	}
	if *jsonPath != "" {
		if err := writeFile(*jsonPath, func(w io.Writer) error {
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			return enc.Encode(rep)
		}); err != nil {
			fmt.Fprintln(os.Stderr, "error: writing JSON report:", err)
			return 1
		}
		fmt.Printf("JSON report: %s\n", *jsonPath)
	}

	if *maxDeadwoodPct >= 0 && rep.DeadwoodPercent > *maxDeadwoodPct {
		fmt.Fprintf(os.Stderr, "\nFailing: deadwood is %.1f%% of spend, above your %.1f%% limit.\n",
			rep.DeadwoodPercent, *maxDeadwoodPct)
		return 1
	}
	return 0
}

func writeFile(path string, write func(io.Writer) error) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return write(file)
}

// reorderArgs moves flags before positional arguments so both
// "analyze --target-cpl 25 export.csv" and
// "analyze export.csv --target-cpl 25" work. The standard flag package
// stops parsing at the first positional argument.
func reorderArgs(args []string) []string {
	valueFlags := map[string]bool{
		"-target-cpl": true, "--target-cpl": true,
		"-target-cpa": true, "--target-cpa": true,
		"-target-cost": true, "--target-cost": true,
		"-currency": true, "--currency": true,
		"-html": true, "--html": true,
		"-cut-sheet": true, "--cut-sheet": true,
		"-json": true, "--json": true,
		"-results-column": true, "--results-column": true,
		"-deadwood-x": true, "--deadwood-x": true,
		"-expensive-x": true, "--expensive-x": true,
		"-max-deadwood-pct": true, "--max-deadwood-pct": true,
		"-lag-days": true, "--lag-days": true,
	}
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
			name := strings.SplitN(arg, "=", 2)[0]
			if valueFlags[name] && !strings.Contains(arg, "=") && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}
