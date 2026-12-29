// Package report renders an analysis.Report for humans and machines:
// a terminal summary, a self-contained HTML page the user opens locally,
// a CSV cut sheet, and JSON. The HTML file has no external assets and
// makes no network requests, so client data stays on the user's machine.
package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/model"
)

// Money formats an amount with a currency symbol where one is common,
// falling back to the ISO code.
func Money(currency string, amount float64) string {
	symbols := map[string]string{
		"USD": "$", "EUR": "€", "GBP": "£", "PKR": "Rs ",
		"AED": "AED ", "SAR": "SAR ", "INR": "₹", "AUD": "A$",
		"CAD": "C$", "SGD": "S$",
	}
	if sym, ok := symbols[strings.ToUpper(currency)]; ok {
		return sym + thousands(amount)
	}
	return strings.ToUpper(currency) + " " + thousands(amount)
}

func thousands(v float64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	parts := strings.Split(s, ".")
	intPart := parts[0]
	var out []byte
	for i, digit := range []byte(intPart) {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, digit)
	}
	result := string(out) + "." + parts[1]
	if neg {
		return "-" + result
	}
	return result
}

// VerdictCounts returns how many ads landed in each verdict, in the
// order a media buyer works through them.
func VerdictCounts(report model.Report) []struct {
	Verdict model.Verdict
	Count   int
	Spend   float64
} {
	order := []model.Verdict{
		model.VerdictPause, model.VerdictTrim, model.VerdictScale,
		model.VerdictWatch, model.VerdictKeep, model.VerdictTooEarly,
	}
	counts := map[model.Verdict]*struct {
		Verdict model.Verdict
		Count   int
		Spend   float64
	}{}
	for _, v := range order {
		counts[v] = &struct {
			Verdict model.Verdict
			Count   int
			Spend   float64
		}{Verdict: v}
	}
	for _, d := range report.Decisions {
		c := counts[d.Verdict]
		c.Count++
		c.Spend += d.Ad.Spend
	}
	out := make([]struct {
		Verdict model.Verdict
		Count   int
		Spend   float64
	}, 0, len(order))
	for _, v := range order {
		out = append(out, *counts[v])
	}
	return out
}

// WriteTerminal prints the report a media buyer reads in the terminal:
// headline numbers first, then the cut list, then the winners.
func WriteTerminal(w io.Writer, report model.Report) {
	m := func(v float64) string { return Money(report.Currency, v) }
	t := report.Totals

	fmt.Fprintf(w, "\nDeadwood for Meta Ads\n")
	fmt.Fprintf(w, "%s", strings.Repeat("=", 60)+"\n")
	fmt.Fprintf(w, "File:    %s\n", report.SourceFile)
	if t.PeriodStart != "" {
		fmt.Fprintf(w, "Period:  %s to %s (%d rows)\n", t.PeriodStart, t.PeriodEnd, t.Rows)
	}
	fmt.Fprintf(w, "Account: %d campaign(s), %d ad set(s), %d ad(s)\n", t.Campaigns, t.AdSets, t.Ads)
	fmt.Fprintf(w, "Spend:   %s for %.0f result(s), %s per result\n", m(t.Spend), t.Results, m(t.CostPerResult))
	fmt.Fprintf(w, "Target:  %s per result (%s)\n", m(report.TargetCostPerResult), report.TargetSource)
	fmt.Fprintf(w, "Score:   %d/100 (%s)\n", report.Score, report.Grade)
	fmt.Fprintf(w, "Deadwood: %s (%.1f%% of spend)   Above-target excess: %s\n",
		m(report.DeadwoodSpend), report.DeadwoodPercent, m(report.ExcessSpend))

	fmt.Fprintf(w, "\nDecisions\n%s\n", strings.Repeat("-", 60))
	for _, c := range VerdictCounts(report) {
		if c.Count > 0 {
			fmt.Fprintf(w, "  %-10s %2d ad(s)   %s\n", c.Verdict, c.Count, m(c.Spend))
		}
	}

	printGroup := func(title string, verdicts ...model.Verdict) {
		var group []model.Decision
		for _, d := range report.Decisions {
			for _, v := range verdicts {
				if d.Verdict == v {
					group = append(group, d)
				}
			}
		}
		if len(group) == 0 {
			return
		}
		fmt.Fprintf(w, "\n%s\n%s\n", title, strings.Repeat("-", 60))
		for _, d := range group {
			fmt.Fprintf(w, "[%s] %s\n", strings.ToUpper(string(d.Verdict)), d.Ad.Ad)
			fmt.Fprintf(w, "    %s / %s\n", d.Ad.Campaign, d.Ad.AdSet)
			fmt.Fprintf(w, "    Spend %s | Results %.0f | Cost/result %s | CTR %.2f%% | Frequency %.1f\n",
				m(d.Ad.Spend), d.Ad.Results, m(d.Ad.CostPerResult), d.Ad.CTR, d.Ad.Frequency)
			fmt.Fprintf(w, "    Why: %s\n", d.Reason)
			fmt.Fprintf(w, "    Do:  %s\n", d.Action)
		}
	}
	printGroup("Cut list: pause and trim", model.VerdictPause, model.VerdictTrim)
	printGroup("Winners: scale these", model.VerdictScale)
	printGroup("Watch, keep, and too early to judge",
		model.VerdictWatch, model.VerdictKeep, model.VerdictTooEarly)

	if len(report.Findings) > 0 {
		fmt.Fprintf(w, "\nAccount findings\n%s\n", strings.Repeat("-", 60))
		for _, f := range report.Findings {
			amount := ""
			if f.Amount > 0 {
				amount = " (" + m(f.Amount) + ")"
			}
			fmt.Fprintf(w, "[%s] %s%s\n    %s\n", strings.ToUpper(f.Severity), f.Title, amount, f.Detail)
		}
	}

	r := report.Reallocation
	if r.FreedBudget > 0 {
		fmt.Fprintf(w, "\nBudget moves\n%s\n", strings.Repeat("-", 60))
		fmt.Fprintf(w, "Freed by pausing deadwood and trimming: %s\n", m(r.FreedBudget))
		for _, move := range r.Moves {
			fmt.Fprintf(w, "  Move %s to %q (%s)\n", m(move.Amount), move.ToAd, move.Note)
		}
		if r.HoldForTesting > 0 {
			fmt.Fprintf(w, "  Hold %s for new creative tests instead of forcing it into winners.\n", m(r.HoldForTesting))
		}
	}
	fmt.Fprintf(w, "\nDeadwood never touches your ad account. You make every change in Ads Manager.\n")
}

// WriteCutSheet writes the decisions as CSV, ready to work through in a
// spreadsheet or hand to a client.
func WriteCutSheet(w io.Writer, report model.Report) error {
	writer := csv.NewWriter(w)
	header := []string{"verdict", "campaign", "ad_set", "ad", "spend", "results",
		"cost_per_result", "ctr_percent", "frequency", "wasted_spend",
		"suggested_budget_change_percent", "confidence", "reason", "action"}
	if err := writer.Write(header); err != nil {
		return err
	}
	decisions := append([]model.Decision(nil), report.Decisions...)
	sort.SliceStable(decisions, func(i, j int) bool {
		return decisions[i].WastedSpend > decisions[j].WastedSpend
	})
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	for _, d := range decisions {
		row := []string{
			string(d.Verdict), d.Ad.Campaign, d.Ad.AdSet, d.Ad.Ad,
			num(d.Ad.Spend), num(d.Ad.Results), num(d.Ad.CostPerResult),
			num(d.Ad.CTR), num(d.Ad.Frequency), num(d.WastedSpend),
			num(d.BudgetChangePct), d.Confidence, d.Reason, d.Action,
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}
