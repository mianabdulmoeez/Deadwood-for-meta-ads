package report

import (
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/model"
)

// WriteHTML writes a single self-contained HTML report. It is a local
// file the user opens in their browser: no server, no uploads, no
// external fonts or scripts, so it works offline and client data never
// leaves the machine.
func WriteHTML(w io.Writer, report model.Report) error {
	m := func(v float64) string { return Money(report.Currency, v) }
	esc := html.EscapeString
	t := report.Totals

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Deadwood report</title>
<style>
:root{--ink:#1c2321;--muted:#5c6a66;--line:#dde3e0;--bg:#f6f4ef;--card:#fff;
--pause:#b3352b;--trim:#c26a1b;--scale:#1e7d4f;--watch:#8a6d1a;--keep:#3d6e8f;--early:#6b7280}
*{box-sizing:border-box}body{margin:0;font:16px/1.55 -apple-system,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;color:var(--ink);background:var(--bg)}
main{max-width:1040px;margin:0 auto;padding:32px 20px 64px}
h1{font-size:30px;margin:0 0 4px}h2{font-size:20px;margin:36px 0 12px}
.sub{color:var(--muted);margin:0 0 24px}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px}
.card{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:16px}
.card .label{font-size:12px;letter-spacing:.06em;text-transform:uppercase;color:var(--muted)}
.card .value{font-size:26px;font-weight:700;margin-top:4px}
.card .note{font-size:13px;color:var(--muted)}
table{width:100%;border-collapse:collapse;background:var(--card);border:1px solid var(--line);border-radius:12px;overflow:hidden}
th,td{text-align:left;padding:10px 12px;border-bottom:1px solid var(--line);vertical-align:top;font-size:14px}
th{background:#efece4;font-size:12px;letter-spacing:.05em;text-transform:uppercase}
tr:last-child td{border-bottom:none}
.badge{display:inline-block;padding:2px 10px;border-radius:999px;color:#fff;font-weight:600;font-size:12px;white-space:nowrap}
.Pause{background:var(--pause)}.Trim{background:var(--trim)}.Scale{background:var(--scale)}
.Watch{background:var(--watch)}.Keep{background:var(--keep)}.TooEarly{background:var(--early)}
.bar-row{display:grid;grid-template-columns:110px 1fr 130px;gap:10px;align-items:center;margin:6px 0;font-size:14px}
.bar{height:14px;background:#e8e4da;border-radius:7px;overflow:hidden}
.bar i{display:block;height:100%}
.finding{background:var(--card);border:1px solid var(--line);border-left:4px solid var(--trim);border-radius:8px;padding:12px 16px;margin:10px 0}
.finding.high{border-left-color:var(--pause)}.finding.low{border-left-color:var(--keep)}
small{color:var(--muted)}footer{margin-top:40px;color:var(--muted);font-size:13px}
@media print{body{background:#fff}main{padding:0}}
</style></head><body><main>
`)

	fmt.Fprintf(&b, "<h1>Deadwood report</h1>\n")
	fmt.Fprintf(&b, `<p class="sub">%s`, esc(report.SourceFile))
	if t.PeriodStart != "" {
		fmt.Fprintf(&b, " &middot; %s to %s", esc(t.PeriodStart), esc(t.PeriodEnd))
	}
	fmt.Fprintf(&b, " &middot; target %s per result (%s)</p>\n",
		m(report.TargetCostPerResult), esc(report.TargetSource))

	card := func(label, value, note string) {
		fmt.Fprintf(&b, `<div class="card"><div class="label">%s</div><div class="value">%s</div><div class="note">%s</div></div>`,
			esc(label), esc(value), esc(note))
	}
	b.WriteString(`<div class="cards">`)
	card("Account score", fmt.Sprintf("%d/100 (%s)", report.Score, report.Grade), "higher is leaner")
	card("Spend", m(t.Spend), fmt.Sprintf("%.0f results at %s each", t.Results, m(t.CostPerResult)))
	card("Deadwood", m(report.DeadwoodSpend), fmt.Sprintf("%.1f%% of spend, no results", report.DeadwoodPercent))
	card("Above target", m(report.ExcessSpend), "extra paid for trim-list results")
	card("Budget freed", m(report.Reallocation.FreedBudget), "by pausing and trimming")
	b.WriteString(`</div>`)

	// Spend by verdict bars.
	b.WriteString("<h2>Where the spend sits</h2>\n")
	maxSpend := 0.0
	for _, c := range VerdictCounts(report) {
		if c.Spend > maxSpend {
			maxSpend = c.Spend
		}
	}
	colors := map[model.Verdict]string{
		model.VerdictPause: "var(--pause)", model.VerdictTrim: "var(--trim)",
		model.VerdictScale: "var(--scale)", model.VerdictWatch: "var(--watch)",
		model.VerdictKeep: "var(--keep)", model.VerdictTooEarly: "var(--early)",
	}
	for _, c := range VerdictCounts(report) {
		if c.Count == 0 {
			continue
		}
		width := 0.0
		if maxSpend > 0 {
			width = c.Spend / maxSpend * 100
		}
		fmt.Fprintf(&b, `<div class="bar-row"><span>%s (%d)</span><span class="bar"><i style="width:%.1f%%;background:%s"></i></span><span>%s</span></div>`+"\n",
			esc(string(c.Verdict)), c.Count, width, colors[c.Verdict], m(c.Spend))
	}

	// Decision table.
	b.WriteString("<h2>Every ad, one decision</h2>\n<table><thead><tr>" +
		"<th>Verdict</th><th>Ad</th><th>Spend</th><th>Results</th><th>Cost/result</th><th>Why, and what to do</th>" +
		"</tr></thead><tbody>\n")
	for _, d := range report.Decisions {
		class := strings.ReplaceAll(string(d.Verdict), " ", "")
		fmt.Fprintf(&b, `<tr><td><span class="badge %s">%s</span></td>`, class, esc(string(d.Verdict)))
		fmt.Fprintf(&b, "<td><strong>%s</strong><br><small>%s / %s</small></td>",
			esc(d.Ad.Ad), esc(d.Ad.Campaign), esc(d.Ad.AdSet))
		fmt.Fprintf(&b, "<td>%s</td><td>%.0f</td><td>%s</td>", m(d.Ad.Spend), d.Ad.Results, m(d.Ad.CostPerResult))
		fmt.Fprintf(&b, "<td>%s<br><strong>Do:</strong> %s</td></tr>\n", esc(d.Reason), esc(d.Action))
	}
	b.WriteString("</tbody></table>\n")

	if len(report.Findings) > 0 {
		b.WriteString("<h2>Account findings</h2>\n")
		for _, f := range report.Findings {
			amount := ""
			if f.Amount > 0 {
				amount = " &middot; " + m(f.Amount)
			}
			fmt.Fprintf(&b, `<div class="finding %s"><strong>%s</strong>%s<br>%s</div>`+"\n",
				esc(f.Severity), esc(f.Title), amount, esc(f.Detail))
		}
	}

	if len(report.Campaigns) > 0 {
		b.WriteString("<h2>Campaigns</h2>\n<table><thead><tr><th>Campaign</th><th>Spend</th><th>Share</th><th>Results</th><th>Cost/result</th></tr></thead><tbody>\n")
		for _, c := range report.Campaigns {
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%.1f%%</td><td>%.0f</td><td>%s</td></tr>\n",
				esc(c.Name), m(c.Spend), c.SharePercent, c.Results, m(c.CostPerResult))
		}
		b.WriteString("</tbody></table>\n")
	}

	r := report.Reallocation
	if r.FreedBudget > 0 {
		b.WriteString("<h2>Budget moves</h2>\n")
		fmt.Fprintf(&b, "<p>Pausing deadwood and trimming expensive ads frees <strong>%s</strong> per period.</p>\n", m(r.FreedBudget))
		if len(r.Moves) > 0 {
			b.WriteString("<table><thead><tr><th>Move to</th><th>Amount</th><th>Note</th></tr></thead><tbody>\n")
			for _, move := range r.Moves {
				fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td></tr>\n",
					esc(move.ToAd), m(move.Amount), esc(move.Note))
			}
			b.WriteString("</tbody></table>\n")
		}
		if r.HoldForTesting > 0 {
			fmt.Fprintf(&b, "<p>Hold <strong>%s</strong> for new creative tests instead of forcing it into winners.</p>\n", m(r.HoldForTesting))
		}
	}

	b.WriteString(`<footer>Generated locally by Deadwood for Meta Ads. ` +
		`Your export never left this machine, and Deadwood never touches your ad account: ` +
		`every change above is yours to make in Ads Manager. ` +
		`Rules and thresholds are documented in docs/how-the-rules-work.md.</footer>`)
	b.WriteString("</main></body></html>\n")

	_, err := io.WriteString(w, b.String())
	return err
}
