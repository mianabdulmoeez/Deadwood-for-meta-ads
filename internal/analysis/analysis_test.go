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
