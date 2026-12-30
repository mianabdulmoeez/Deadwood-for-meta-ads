// Package analysis turns export rows into decisions.
//
// The rules are intentionally plain and documented in
// docs/how-the-rules-work.md. A media buyer should be able to read a
// verdict, see the number behind it, and disagree with it. Nothing here
// is a black box, and every threshold is a flag on the command line.
package analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/model"
)

// Analyze aggregates rows per ad and applies the decision rules.
func Analyze(rows []model.Row, sourceFile string, cfg model.Config) model.Report {
	cfg = cfg.WithDefaults()
	totals := buildTotals(rows, nil)
	ads := aggregate(rows, cfg, totals.PeriodEnd)
	totals.Ads = len(ads)

	target := cfg.TargetCostPerResult
	targetSource := "you set it"
	if target <= 0 {
		target = totals.CostPerResult
		targetSource = "account average (set --target-cpl or --target-cpa for a real verdict)"
	}

	decisions := make([]model.Decision, 0, len(ads))
	var deadwood, excess float64
	for _, ad := range ads {
		d := decide(ad, target, cfg)
		decisions = append(decisions, d)
		switch d.Verdict {
		case model.VerdictPause:
			deadwood += d.WastedSpend
		case model.VerdictTrim:
			excess += d.WastedSpend
		}
	}
	sortDecisions(decisions)

	report := model.Report{
		GeneratedAt:         time.Now(),
		SourceFile:          sourceFile,
		Currency:            cfg.Currency,
		TargetCostPerResult: target,
		TargetSource:        targetSource,
		Totals:              totals,
		DeadwoodSpend:       deadwood,
		ExcessSpend:         excess,
		Decisions:           decisions,
		Campaigns:           rollup(rows, totals.Spend, func(r model.Row) string { return r.Campaign }),
	}
	if totals.Spend > 0 {
		report.DeadwoodPercent = deadwood / totals.Spend * 100
	}
	if hasPlacements(rows) {
		report.Placements = rollup(rows, totals.Spend, func(r model.Row) string { return r.Placement })
	}
	report.Findings = buildFindings(rows, decisions, report, target, cfg)
	report.Reallocation = buildReallocation(decisions)
	report.Score, report.Grade = score(report)
	return report
}

func aggregate(rows []model.Row, cfg model.Config, periodEnd string) []model.AdSummary {
	type bucket struct {
		summary   model.AdSummary
		dates     map[string]bool
		freqSpend float64 // spend-weighted frequency numerator
		daily     []model.Row
	}
	buckets := map[string]*bucket{}
	var order []string

	for _, r := range rows {
		key := r.Campaign + "\x00" + r.AdSet + "\x00" + r.Ad
		b, ok := buckets[key]
		if !ok {
			b = &bucket{
				summary: model.AdSummary{Campaign: r.Campaign, AdSet: r.AdSet, Ad: r.Ad},
				dates:   map[string]bool{},
			}
			buckets[key] = b
			order = append(order, key)
		}
		s := &b.summary
		s.Spend += r.Spend
		s.Impressions += r.Impressions
		s.Clicks += r.Clicks
		s.Results += r.Results
		s.Revenue += r.Revenue
		b.freqSpend += r.Frequency * r.Spend
		if r.Date != "" {
			b.dates[r.Date] = true
			b.daily = append(b.daily, r)
			if s.FirstDate == "" || r.Date < s.FirstDate {
				s.FirstDate = r.Date
			}
			if r.Date > s.LastDate {
				s.LastDate = r.Date
			}
		}
	}

	ads := make([]model.AdSummary, 0, len(order))
	for _, key := range order {
		b := buckets[key]
		s := b.summary
		s.Days = len(b.dates)
		if s.Impressions > 0 {
			s.CTR = s.Clicks / s.Impressions * 100
			s.CPM = s.Spend / s.Impressions * 1000
		}
		if s.Clicks > 0 {
			s.CPC = s.Spend / s.Clicks
		}
		if s.Results > 0 {
			s.CostPerResult = s.Spend / s.Results
		}
		if s.Spend > 0 {
			s.Frequency = b.freqSpend / s.Spend
			s.ROAS = s.Revenue / s.Spend
		}
		s.CTRChangePercent = ctrTrend(b.daily)
		s.MatureSpend = matureSpend(b.daily, s.Spend, cfg.LagDays, periodEnd)
		ads = append(ads, s)
	}
	return ads
}

// matureSpend returns the spend old enough to judge: dated spend on
// or before periodEnd minus the conversion-lag window. Recent spend
// may still convert (lead lag, offline imports, attribution delay),
// so it does not count toward a zero-result Pause verdict. With no
// lag window, no period end, or no dated rows, all spend is mature
// and the original spend-only rule applies unchanged. Dates are
// expected in ISO form (2026-12-01), which is what Ads Manager
// exports; an unparseable date is treated as mature rather than
// silently excusing the spend.
func matureSpend(daily []model.Row, totalSpend float64, lagDays int, periodEnd string) float64 {
	if lagDays <= 0 || periodEnd == "" || len(daily) == 0 {
		return totalSpend
	}
	end, err := time.Parse("2006-01-02", periodEnd)
	if err != nil {
		return totalSpend
	}
	cutoff := end.AddDate(0, 0, -lagDays)
	var mature float64
	for _, r := range daily {
		day, err := time.Parse("2006-01-02", r.Date)
		if err != nil || !day.After(cutoff) {
			mature += r.Spend
		}
	}
	// Spend on undated rows (a mixed export) cannot be aged; count it
	// as mature so the guardrail never hides spend it cannot date.
	var dated float64
	for _, r := range daily {
		dated += r.Spend
	}
	if undated := totalSpend - dated; undated > 0 {
		mature += undated
	}
	return mature
}

// ctrTrend compares click-through rate in the second half of the period
// with the first half. It needs at least four dated rows to mean
// anything; otherwise it returns 0 and fatigue is judged on frequency.
func ctrTrend(daily []model.Row) float64 {
	if len(daily) < 4 {
		return 0
	}
	sorted := append([]model.Row(nil), daily...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })
	half := len(sorted) / 2
	ctr := func(part []model.Row) float64 {
		var clicks, impressions float64
		for _, r := range part {
			clicks += r.Clicks
			impressions += r.Impressions
		}
		if impressions == 0 {
			return 0
		}
		return clicks / impressions
	}
	first, second := ctr(sorted[:half]), ctr(sorted[half:])
	if first == 0 {
		return 0
	}
	return (second - first) / first * 100
}

func buildTotals(rows []model.Row, ads []model.AdSummary) model.Totals {
	t := model.Totals{Ads: len(ads), Rows: len(rows)}
	campaigns := map[string]bool{}
	adSets := map[string]bool{}
	for _, r := range rows {
		t.Spend += r.Spend
		t.Impressions += r.Impressions
		t.Clicks += r.Clicks
		t.Results += r.Results
		t.Revenue += r.Revenue
		campaigns[r.Campaign] = true
		adSets[r.Campaign+"\x00"+r.AdSet] = true
		if r.Date != "" {
			if t.PeriodStart == "" || r.Date < t.PeriodStart {
				t.PeriodStart = r.Date
			}
			if r.Date > t.PeriodEnd {
				t.PeriodEnd = r.Date
			}
		}
	}
	t.Campaigns = len(campaigns)
	t.AdSets = len(adSets)
	if t.Results > 0 {
		t.CostPerResult = t.Spend / t.Results
	}
	return t
}

func decide(ad model.AdSummary, target float64, cfg model.Config) model.Decision {
	d := model.Decision{Ad: ad, Confidence: "medium"}
	fatigued := ad.Frequency >= 2.5 && ad.CTRChangePercent <= -25

	switch {
	case ad.Spend == 0:
		d.Verdict = model.VerdictWatch
		d.Reason = "No spend in this period."
		d.Action = "Nothing to do. It is either paused or not delivering."
		d.Confidence = "low"

	case target <= 0:
		// No results anywhere in the account, so there is no target to
		// judge against. Say so instead of inventing one.
		d.Verdict = model.VerdictWatch
		d.Reason = "The account recorded no results in this period, so there is no cost-per-result target to judge against."
		d.Action = "Check tracking first (pixel / Conversions API), then re-export. Set --target-cpl if you know what a result may cost."
		d.Confidence = "low"

	case ad.Results == 0 && cfg.LagDays > 0 && ad.Spend >= cfg.DeadwoodMultiplier*target && ad.MatureSpend < cfg.DeadwoodMultiplier*target:
		// The spend threshold is crossed, but not by spend old enough
		// to judge. Results from inside the lag window may not have
		// landed yet, so this is held, not paused, and none of it
		// counts as deadwood.
		d.Verdict = model.VerdictTooEarly
		d.Reason = fmt.Sprintf("Zero results after %.1fx target spend, but only %.1fx of it is older than your %d-day conversion-lag window. The rest may still convert.", ad.Spend/target, ad.MatureSpend/target, cfg.LagDays)
		d.Action = fmt.Sprintf("Hold it. Check lead lag and offline/CRM conversions, then re-export after the %d-day window and judge the mature spend.", cfg.LagDays)
		d.Confidence = "low"

	case ad.Results == 0 && ad.Spend >= cfg.DeadwoodMultiplier*target:
		d.Verdict = model.VerdictPause
		d.WastedSpend = ad.Spend
		d.Reason = fmt.Sprintf("Spent %.1fx the target cost of one result and produced none.", ad.Spend/target)
		if cfg.LagDays > 0 {
			d.Reason = fmt.Sprintf("Spent %.1fx the target cost of one result and produced none, and %.1fx of that spend is older than your %d-day conversion-lag window.", ad.Spend/target, ad.MatureSpend/target, cfg.LagDays)
		}
		d.Action = "Pause it. If the angle matters, relaunch as a fresh test with a new hook, do not keep feeding this one."
		if ad.Spend >= 3*target {
			d.Confidence = "high"
		}

	case ad.Results == 0:
		d.Verdict = model.VerdictTooEarly
		d.Reason = fmt.Sprintf("No results yet, but spend is only %.1fx the target. Too early to call.", ad.Spend/target)
		d.Action = fmt.Sprintf("Let it reach %.1fx target spend, then judge. Do not scale it before the first result.", cfg.DeadwoodMultiplier)
		d.Confidence = "low"

	case ad.CostPerResult > cfg.ExpensiveMultiplier*target && ad.Spend >= 2*target:
		d.Verdict = model.VerdictTrim
		d.WastedSpend = ad.Spend - ad.Results*target
		d.BudgetChangePct = -30
		d.Reason = fmt.Sprintf("Cost per result is %.1fx target over enough spend to trust it.", ad.CostPerResult/target)
		d.Action = "Cut budget by about 30% or pause the weakest placement/audience inside it. Move the freed money to a Scale ad."
		if ad.Results >= 5 {
			d.Confidence = "high"
		}

	case ad.CostPerResult <= 0.85*target && ad.Results >= cfg.MinResultsToScale:
		d.Verdict = model.VerdictScale
		d.BudgetChangePct = 20
		d.Reason = fmt.Sprintf("Cost per result is %.0f%% under target across %.0f results.", (1-ad.CostPerResult/target)*100, ad.Results)
		d.Action = "Raise budget about 20% at a time and watch cost per result for two days after each step."
		if ad.Results >= 10 {
			d.Confidence = "high"
		}

	case ad.CostPerResult <= 1.15*target && ad.Results >= 2:
		d.Verdict = model.VerdictKeep
		d.Reason = "Cost per result is close to target. It is doing its job."
		d.Action = "Leave it alone. Spend your attention on the Pause and Trim list."

	case ad.Spend < 0.5*target && ad.Results < 2:
		d.Verdict = model.VerdictTooEarly
		d.Reason = "Not enough spend or results to judge yet."
		d.Action = "Keep testing until it has spent at least the target cost of one result."
		d.Confidence = "low"

	default:
		d.Verdict = model.VerdictWatch
		d.Reason = fmt.Sprintf("Cost per result is %.1fx target. Not a clear cut, not a winner.", ad.CostPerResult/target)
		d.Action = "Watch it for another cycle. If it crosses the trim line, cut it then."
	}

	if fatigued {
		note := fmt.Sprintf(" Creative fatigue: frequency %.1f and CTR down %.0f%% in the second half of the period.",
			ad.Frequency, math.Abs(ad.CTRChangePercent))
		d.Reason += note
		if d.Verdict == model.VerdictKeep || d.Verdict == model.VerdictScale {
			d.Action += " Prepare a fresh creative now; this one is wearing out."
		}
		if d.Verdict == model.VerdictKeep {
			d.Verdict = model.VerdictWatch
		}
	}
	return d
}

func sortDecisions(decisions []model.Decision) {
	rank := map[model.Verdict]int{
		model.VerdictPause: 0, model.VerdictTrim: 1, model.VerdictScale: 2,
		model.VerdictWatch: 3, model.VerdictKeep: 4, model.VerdictTooEarly: 5,
	}
	sort.SliceStable(decisions, func(i, j int) bool {
		if rank[decisions[i].Verdict] != rank[decisions[j].Verdict] {
			return rank[decisions[i].Verdict] < rank[decisions[j].Verdict]
		}
		return decisions[i].Ad.Spend > decisions[j].Ad.Spend
	})
}

func buildFindings(rows []model.Row, decisions []model.Decision, report model.Report, target float64, cfg model.Config) []model.Finding {
	var findings []model.Finding
	total := report.Totals.Spend

	if report.DeadwoodSpend > 0 {
		sev := "medium"
		if report.DeadwoodPercent >= 15 {
			sev = "high"
		}
		findings = append(findings, model.Finding{
			Kind: "deadwood", Severity: sev,
			Title: "Budget spent on ads with no results",
			Detail: fmt.Sprintf("%.1f%% of spend went to ads that spent at least %.1fx the target cost of a result and produced none. That is the first money to reclaim.",
				report.DeadwoodPercent, cfg.DeadwoodMultiplier),
			Amount: report.DeadwoodSpend,
		})
	}
	if report.ExcessSpend > 0 {
		findings = append(findings, model.Finding{
			Kind: "expensive", Severity: "medium",
			Title:  "Results bought far above target",
			Detail: "Trim ads are producing, but at a cost per result well above target. The amount shown is what those same results would have cost at target.",
			Amount: report.ExcessSpend,
		})
	}

	// Fragmentation: many ad sets each spending too little to learn.
	if target > 0 {
		adSetSpend := map[string]float64{}
		for _, r := range rows {
			adSetSpend[r.Campaign+"\x00"+r.AdSet] += r.Spend
		}
		small, smallSpend := 0, 0.0
		for _, spend := range adSetSpend {
			if spend > 0 && spend < target {
				small++
				smallSpend += spend
			}
		}
		if small >= 5 && total > 0 && smallSpend/total >= 0.10 {
			findings = append(findings, model.Finding{
				Kind: "fragmentation", Severity: "medium",
				Title: "Budget spread too thin to learn",
				Detail: fmt.Sprintf("%d ad sets each spent less than the cost of one target result (%.1f%% of spend combined). None of them can prove anything at that level; consolidate into fewer ad sets.",
					small, smallSpend/total*100),
				Amount: smallSpend,
			})
		}
	}

	// Dead placements: a placement eating budget with no results.
	for _, p := range report.Placements {
		if target > 0 && p.Results == 0 && p.Spend >= target {
			findings = append(findings, model.Finding{
				Kind: "placement", Severity: "medium",
				Title:  "Placement spending with no results: " + p.Name,
				Detail: "Consider excluding this placement or splitting it into its own ad set with a capped budget.",
				Amount: p.Spend,
			})
		}
	}

	lagHeld, lagHeldSpend := 0, 0.0
	for _, d := range decisions {
		if strings.Contains(d.Reason, "conversion-lag window") && d.Verdict == model.VerdictTooEarly {
			lagHeld++
			lagHeldSpend += d.Ad.Spend
		}
	}
	if lagHeld > 0 {
		findings = append(findings, model.Finding{
			Kind: "conversion-lag", Severity: "low",
			Title:  fmt.Sprintf("%d zero-result ad(s) held for conversion lag", lagHeld),
			Detail: "These crossed the spend threshold only inside your lag window, so Deadwood held them instead of pausing. Re-export once the window passes; if the mature spend still shows no results, they become Pause.",
			Amount: lagHeldSpend,
		})
	}

	fatigue := 0
	for _, d := range decisions {
		if strings.Contains(d.Reason, "Creative fatigue") {
			fatigue++
		}
	}
	if fatigue > 0 {
		findings = append(findings, model.Finding{
			Kind: "fatigue", Severity: "low",
			Title:  fmt.Sprintf("%d ad(s) showing creative fatigue", fatigue),
			Detail: "Frequency is high and click-through rate fell in the second half of the period. Queue fresh hooks before cost per result climbs.",
		})
	}

	winners := 0
	for _, d := range decisions {
		if d.Verdict == model.VerdictScale {
			winners++
		}
	}
	if winners == 0 && report.Totals.Results > 0 {
		findings = append(findings, model.Finding{
			Kind: "no-winner", Severity: "medium",
			Title:  "No clear winner to scale",
			Detail: "No ad is beating target with enough results behind it. The next lever is new creative angles, not budget shuffling.",
		})
	}
	return findings
}

func buildReallocation(decisions []model.Decision) model.Reallocation {
	var freed float64
	var winners []model.Decision
	for _, d := range decisions {
		switch d.Verdict {
		case model.VerdictPause:
			freed += d.Ad.Spend
		case model.VerdictTrim:
			freed += d.Ad.Spend * 0.30 // the suggested 30% cut
		case model.VerdictScale:
			winners = append(winners, d)
		}
	}
	realloc := model.Reallocation{FreedBudget: freed}
	if freed == 0 || len(winners) == 0 {
		realloc.HoldForTesting = freed
		return realloc
	}
	// Each winner can absorb about 20% more than it already spends in a
	// period without a learning reset. Anything beyond that is held
	// for new creative tests instead of being forced into winners.
	var capacity float64
	for _, w := range winners {
		capacity += w.Ad.Spend * 0.20
	}
	toWinners := math.Min(freed, capacity)
	for _, w := range winners {
		share := 0.0
		if capacity > 0 {
			share = toWinners * (w.Ad.Spend * 0.20 / capacity)
		}
		if share > 0 {
			realloc.Moves = append(realloc.Moves, model.Move{
				ToAd: w.Ad.Ad, Amount: share,
				Note: "about +20% on its period spend; step up gradually, not in one jump",
			})
		}
	}
	realloc.ToWinners = toWinners
	realloc.HoldForTesting = freed - toWinners
	return realloc
}

func score(report model.Report) (int, string) {
	if report.Totals.Spend == 0 {
		return 0, "F"
	}
	wasteRatio := (report.DeadwoodSpend + report.ExcessSpend) / report.Totals.Spend
	value := 100 - wasteRatio*75
	for _, f := range report.Findings {
		switch f.Severity {
		case "high":
			value -= 4
		case "medium":
			value -= 2
		default:
			value -= 1
		}
	}
	if value < 0 {
		value = 0
	}
	if value > 100 {
		value = 100
	}
	s := int(math.Round(value))
	switch {
	case s >= 90:
		return s, "A"
	case s >= 75:
		return s, "B"
	case s >= 60:
		return s, "C"
	case s >= 40:
		return s, "D"
	default:
		return s, "F"
	}
}

func rollup(rows []model.Row, totalSpend float64, key func(model.Row) string) []model.Rollup {
	byName := map[string]*model.Rollup{}
	for _, r := range rows {
		name := key(r)
		if name == "" {
			continue
		}
		entry, ok := byName[name]
		if !ok {
			entry = &model.Rollup{Name: name}
			byName[name] = entry
		}
		entry.Spend += r.Spend
		entry.Results += r.Results
	}
	out := make([]model.Rollup, 0, len(byName))
	for _, entry := range byName {
		if entry.Results > 0 {
			entry.CostPerResult = entry.Spend / entry.Results
		}
		if totalSpend > 0 {
			entry.SharePercent = entry.Spend / totalSpend * 100
		}
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Spend > out[j].Spend })
	return out
}

func hasPlacements(rows []model.Row) bool {
	seen := map[string]bool{}
	for _, r := range rows {
		if r.Placement != "" {
			seen[r.Placement] = true
		}
	}
	return len(seen) >= 2
}
