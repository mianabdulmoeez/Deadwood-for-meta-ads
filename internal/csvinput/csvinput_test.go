package csvinput

import (
	"strings"
	"testing"
)

const sampleExport = `Day,Campaign name,Ad set name,Ad name,Amount spent (USD),Impressions,Reach,Frequency,Link clicks,Results,Cost per result
2026-12-01,Lead Gen,Broad,Winner Video,"$72.50","3,100","2,400",1.29,55,4,$18.13
2026-12-01,Lead Gen,Interests,Dead Carousel,$46.00,"2,050","1,500",1.37,10,0,-
2026-12-02,Lead Gen,Broad,Winner Video,$68.00,"2,950","2,300",1.28,50,3,$22.67
`

func TestParseMetaExport(t *testing.T) {
	rows, err := Parse(strings.NewReader(sampleExport), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(rows))
	}
	if rows[0].Ad != "Winner Video" || rows[0].Spend != 72.50 || rows[0].Results != 4 {
		t.Fatalf("unexpected first row: %+v", rows[0])
	}
	if rows[1].Results != 0 {
		t.Fatalf("dash should parse as zero results, got %v", rows[1].Results)
	}
}

func TestParseMissingColumnsExplains(t *testing.T) {
	_, err := Parse(strings.NewReader("Campaign name,Impressions\nSpring,1000\n"), Options{})
	if err == nil || !strings.Contains(err.Error(), "spend and results") {
		t.Fatalf("expected a helpful missing-columns error, got %v", err)
	}
}

func TestResultsColumnOverride(t *testing.T) {
	export := "Campaign name,Ad name,Amount spent,Results,Leads\n" +
		"Lead Gen,Winner,100,10,4\n"
	rows, err := Parse(strings.NewReader(export), Options{ResultsColumn: "Leads"})
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Results != 4 {
		t.Fatalf("override should pick Leads=4, got %v", rows[0].Results)
	}
}

func TestParseNumberShapes(t *testing.T) {
	cases := map[string]float64{
		"1,234.56": 1234.56, "$42": 42, "12.3%": 12.3,
		"-": 0, "": 0, "(15.50)": -15.50,
	}
	for in, want := range cases {
		if got := parseNumber(in); got != want {
			t.Errorf("parseNumber(%q) = %v, want %v", in, got, want)
		}
	}
}
