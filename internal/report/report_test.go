package report

import (
	"strings"
	"testing"

	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/analysis"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/csvinput"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/model"
	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/sample"
)

func sampleReport(t *testing.T) model.Report {
	t.Helper()
	rows, err := csvinput.Parse(strings.NewReader(sample.CSV), csvinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return analysis.Analyze(rows, "sample.csv", model.Config{TargetCostPerResult: 25})
}

func TestTerminalReportMentionsCutList(t *testing.T) {
	var b strings.Builder
	WriteTerminal(&b, sampleReport(t))
	out := b.String()
	for _, want := range []string{"Deadwood", "Cut list", "Carousel - Feature List", "Budget moves"} {
		if !strings.Contains(out, want) {
			t.Errorf("terminal report missing %q", want)
		}
	}
}

func TestHTMLReportIsSelfContained(t *testing.T) {
	var b strings.Builder
	if err := WriteHTML(&b, sampleReport(t)); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "Deadwood report") || !strings.Contains(out, "Pause") {
		t.Fatal("HTML report missing expected content")
	}
	for _, forbidden := range []string{"http://", "https://", "<script", "@import"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("HTML report must work offline with no external assets, found %q", forbidden)
		}
	}
}

func TestCutSheetHasHeaderAndRows(t *testing.T) {
	var b strings.Builder
	if err := WriteCutSheet(&b, sampleReport(t)); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) < 5 || !strings.HasPrefix(lines[0], "verdict,campaign,ad_set,ad") {
		t.Fatalf("unexpected cut sheet:\n%s", b.String())
	}
}

func TestMoneyFormatting(t *testing.T) {
	if got := Money("USD", 1234.5); got != "$1,234.50" {
		t.Errorf("Money USD = %q", got)
	}
	if got := Money("PKR", 5000); got != "Rs 5,000.00" {
		t.Errorf("Money PKR = %q", got)
	}
}
