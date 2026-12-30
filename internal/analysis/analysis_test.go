package analysis

import (
	"strings"
	"testing"

	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/csvinput"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/model"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/sample"
)

func verdictFor(t *testing.T, report model.Report, ad string) model.Decision {
	t.Helper()
	for _, d := range report.Decisions {
		if d.Ad.Ad == ad {
			return d
		}
	}
	t.Fatalf("no decision for ad %q", ad)
	return model.Decision{}
}

func TestSampleAccountDecisions(t *testing.T) {
	rows, err := csvinput.Parse(strings.NewReader(sample.CSV), csvinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	report := Analyze(rows, "sample", model.Config{TargetCostPerResult: 25})

	cases := map[string]model.Verdict{
		"Video - Customer Story":       model.VerdictScale,
		"Static - Book a Call":         model.VerdictScale,
		"Carousel - Feature List":      model.VerdictPause,
		"Image - Generic Stock Photo":  model.VerdictPause,
		"Static - We Miss You":         model.VerdictPause,
		"Video - Founder Talking Head": model.VerdictTrim,
		"New Angle - Price Anchor":     model.VerdictTooEarly,
	}
	for ad, want := range cases {
		if got := verdictFor(t, report, ad).Verdict; got != want {
			t.Errorf("%s: verdict %s, want %s", ad, got, want)
		}
	}

	if report.DeadwoodSpend <= 0 || report.DeadwoodPercent <= 0 {
		t.Errorf("expected deadwood spend, got %.2f (%.1f%%)", report.DeadwoodSpend, report.DeadwoodPercent)
	}
	if report.Reallocation.FreedBudget <= report.DeadwoodSpend {
		t.Errorf("freed budget should include the trim cut as well: %+v", report.Reallocation)
	}
	if len(report.Reallocation.Moves) == 0 {
		t.Error("expected budget moves toward winners")
	}
}

func TestFatigueIsFlagged(t *testing.T) {
	rows, err := csvinput.Parse(strings.NewReader(sample.CSV), csvinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	report := Analyze(rows, "sample", model.Config{TargetCostPerResult: 25})
	d := verdictFor(t, report, "UGC Hook - Three Mistakes")
	if !strings.Contains(d.Reason, "fatigue") {
		t.Fatalf("expected fatigue note, got reason %q (CTR change %.1f%%, frequency %.1f)",
			d.Reason, d.Ad.CTRChangePercent, d.Ad.Frequency)
	}
}

func TestNoResultsAnywhereSaysSo(t *testing.T) {
	rows := []model.Row{
		{Campaign: "C", AdSet: "S", Ad: "Only Ad", Spend: 200, Impressions: 5000, Clicks: 40},
	}
	report := Analyze(rows, "x", model.Config{})
	d := report.Decisions[0]
	if d.Verdict != model.VerdictWatch || !strings.Contains(d.Action, "tracking") {
		t.Fatalf("expected a tracking warning, got %s / %q", d.Verdict, d.Action)
	}
}

func TestWinnerNeedsEnoughResults(t *testing.T) {
	// One lucky cheap result must not be called a winner.
	rows := []model.Row{
		{Campaign: "C", AdSet: "S", Ad: "Lucky", Spend: 10, Results: 1, Impressions: 1000, Clicks: 20},
		{Campaign: "C", AdSet: "S", Ad: "Proven", Spend: 300, Results: 20, Impressions: 20000, Clicks: 300},
	}
	report := Analyze(rows, "x", model.Config{TargetCostPerResult: 25})
	if got := verdictFor(t, report, "Lucky").Verdict; got == model.VerdictScale {
		t.Fatal("one result should not earn a Scale verdict")
	}
	if got := verdictFor(t, report, "Proven").Verdict; got != model.VerdictScale {
		t.Fatalf("proven winner should scale, got %s", got)
	}
}

func TestConversionLagHoldsRecentZeroResultAd(t *testing.T) {
	// Period ends 2026-12-14, lag window 3 days, so spend after
	// 2026-12-11 is too recent to judge. "New Test" crossed 2x target
	// only inside that window, so it is held, not paused, and none of
	// its spend counts as deadwood. "Old Test" crossed it on mature
	// spend, so the Pause verdict stands.
	rows := []model.Row{
		{Date: "2026-12-01", Campaign: "C", AdSet: "S", Ad: "Winner", Spend: 500, Results: 25, Impressions: 20000, Clicks: 400},
		{Date: "2026-12-14", Campaign: "C", AdSet: "S", Ad: "Winner", Spend: 50, Results: 2, Impressions: 2000, Clicks: 40},
		{Date: "2026-12-13", Campaign: "C", AdSet: "S", Ad: "New Test", Spend: 40, Impressions: 2000, Clicks: 30},
		{Date: "2026-12-14", Campaign: "C", AdSet: "S", Ad: "New Test", Spend: 40, Impressions: 2000, Clicks: 30},
		{Date: "2026-12-01", Campaign: "C", AdSet: "S", Ad: "Old Test", Spend: 80, Impressions: 4000, Clicks: 60},
		{Date: "2026-12-14", Campaign: "C", AdSet: "S", Ad: "Old Test", Spend: 10, Impressions: 500, Clicks: 8},
	}
	report := Analyze(rows, "x", model.Config{TargetCostPerResult: 25, LagDays: 3})

	held := verdictFor(t, report, "New Test")
	if held.Verdict != model.VerdictTooEarly {
		t.Fatalf("recent zero-result ad should be held as Too early, got %s / %q", held.Verdict, held.Reason)
	}
	if !strings.Contains(held.Reason, "conversion-lag") {
		t.Fatalf("held reason should name the lag window, got %q", held.Reason)
	}
	if got := verdictFor(t, report, "Old Test").Verdict; got != model.VerdictPause {
		t.Fatalf("mature zero-result ad should still pause, got %s", got)
	}
	if report.DeadwoodSpend != 90 {
		t.Fatalf("deadwood should count only the mature Pause ad ($90), got %.2f", report.DeadwoodSpend)
	}
	found := false
	for _, f := range report.Findings {
		if f.Kind == "conversion-lag" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected a conversion-lag finding for the held ad")
	}
}

func TestNoLagWindowKeepsSpendOnlyRule(t *testing.T) {
	// Without --lag-days, behaviour is exactly as before: a recent
	// zero-result ad past 2x target is Pause.
	rows := []model.Row{
		{Date: "2026-12-14", Campaign: "C", AdSet: "S", Ad: "New Test", Spend: 80, Impressions: 4000, Clicks: 60},
		{Date: "2026-12-14", Campaign: "C", AdSet: "S", Ad: "Winner", Spend: 500, Results: 25, Impressions: 20000, Clicks: 400},
	}
	report := Analyze(rows, "x", model.Config{TargetCostPerResult: 25})
	if got := verdictFor(t, report, "New Test").Verdict; got != model.VerdictPause {
		t.Fatalf("without a lag window the spend-only rule should pause it, got %s", got)
	}
}

func TestLagWindowWithoutDatesDoesNotExcuseSpend(t *testing.T) {
	// No daily breakdown means spend cannot be aged, so the guardrail
	// must not silently excuse it.
	rows := []model.Row{
		{Campaign: "C", AdSet: "S", Ad: "Undated", Spend: 80, Impressions: 4000, Clicks: 60},
		{Campaign: "C", AdSet: "S", Ad: "Winner", Spend: 500, Results: 25, Impressions: 20000, Clicks: 400},
	}
	report := Analyze(rows, "x", model.Config{TargetCostPerResult: 25, LagDays: 7})
	if got := verdictFor(t, report, "Undated").Verdict; got != model.VerdictPause {
		t.Fatalf("undated spend should not be excused by the lag window, got %s", got)
	}
}
