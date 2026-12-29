// Package csvinput reads Meta Ads Manager CSV exports.
//
// Meta's export headers are not stable: they change with the columns a
// user picked, the account currency, and the interface language. This
// package therefore maps headers by normalized aliases instead of exact
// names, and fails with a helpful message when the columns Deadwood
// truly needs (spend and results) are missing.
package csvinput

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/mianabdulmoeez/deadwood-for-meta-ads/internal/model"
)

// Options lets the caller override column detection.
type Options struct {
	// ResultsColumn is the exact header to use for results, for accounts
	// where several result columns exist (leads and purchases, say).
	ResultsColumn string
}

// Parse reads an export from r and returns one model.Row per data line.
func Parse(r io.Reader, opts Options) ([]model.Row, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1 // tolerate ragged exports
	reader.TrimLeadingSpace = true
	reader.LazyQuotes = true

	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("reading CSV: %w", err)
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("the file has a header but no data rows; export at least one day of ad-level data")
	}

	headers := records[0]
	cols := mapColumns(headers, opts.ResultsColumn)
	if cols.spend < 0 || cols.results < 0 {
		return nil, fmt.Errorf(
			"could not find the columns Deadwood needs (spend and results) in this export.\n"+
				"Columns found: %s\n"+
				"In Ads Manager, export at ad level and include Amount spent plus Results "+
				"(or Leads / Purchases). See docs/exporting-from-meta.md",
			strings.Join(headers, ", "))
	}

	var rows []model.Row
	for _, rec := range records[1:] {
		get := func(idx int) string {
			if idx < 0 || idx >= len(rec) {
				return ""
			}
			return strings.TrimSpace(rec[idx])
		}
		row := model.Row{
			Date:        get(cols.date),
			Campaign:    get(cols.campaign),
			AdSet:       get(cols.adSet),
			Ad:          get(cols.ad),
			Placement:   get(cols.placement),
			Spend:       parseNumber(get(cols.spend)),
			Impressions: parseNumber(get(cols.impressions)),
			Reach:       parseNumber(get(cols.reach)),
			Frequency:   parseNumber(get(cols.frequency)),
			Clicks:      parseNumber(get(cols.clicks)),
			Results:     parseNumber(get(cols.results)),
			Revenue:     parseNumber(get(cols.revenue)),
		}
		// Fall back to coarser names so campaign- or ad-set-level
		// exports still produce a usable report.
		if row.Ad == "" {
			row.Ad = row.AdSet
		}
		if row.Ad == "" {
			row.Ad = row.Campaign
		}
		if row.Ad == "" || isTotalRow(row) {
			continue
		}
		if row.Campaign == "" {
			row.Campaign = "(no campaign name)"
		}
		if row.AdSet == "" {
			row.AdSet = "(no ad set name)"
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("no usable data rows found; check the export is at ad, ad set, or campaign level")
	}
	return rows, nil
}

func isTotalRow(row model.Row) bool {
	for _, name := range []string{row.Ad, row.AdSet, row.Campaign} {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "total", "totals", "grand total", "account total":
			return true
		}
	}
	return false
}

type columns struct {
	date, campaign, adSet, ad, placement int
	spend, impressions, reach, frequency int
	clicks, results, revenue             int
}

func mapColumns(headers []string, resultsOverride string) columns {
	cols := columns{date: -1, campaign: -1, adSet: -1, ad: -1, placement: -1,
		spend: -1, impressions: -1, reach: -1, frequency: -1,
		clicks: -1, results: -1, revenue: -1}

	normalized := make([]string, len(headers))
	for i, h := range headers {
		normalized[i] = normalizeHeader(h)
	}

	find := func(aliases ...string) int {
		for _, alias := range aliases {
			for i, h := range normalized {
				if h == alias {
					return i
				}
			}
		}
		return -1
	}
	findPrefix := func(prefix string) int {
		for i, h := range normalized {
			if strings.HasPrefix(h, prefix) {
				return i
			}
		}
		return -1
	}

	cols.date = find("day", "date", "reportingstarts", "startdate", "reportingstart")
	cols.campaign = find("campaignname", "campaign")
	cols.adSet = find("adsetname", "adset")
	cols.ad = find("adname", "ad")
	cols.placement = find("placement", "platformposition", "deviceplatform")
	cols.impressions = find("impressions")
	cols.reach = find("reach")
	cols.frequency = find("frequency")
	cols.clicks = find("linkclicks", "clicksall", "clicks", "outboundclicks")

	// "Amount spent (USD)" normalizes to "amountspentusd", so match by
	// prefix; plain "spend" and "cost" appear in some export templates.
	cols.spend = findPrefix("amountspent")
	if cols.spend < 0 {
		cols.spend = find("spend", "cost", "amountspent")
	}

	if resultsOverride != "" {
		want := normalizeHeader(resultsOverride)
		for i, h := range normalized {
			if h == want {
				cols.results = i
				break
			}
		}
	}
	if cols.results < 0 {
		// Priority matters: an export can carry Results, Leads and
		// Purchases side by side. Results is what the campaign was
		// optimized for, so it wins.
		cols.results = find("results", "result", "leads", "websiteleads",
			"purchases", "websitepurchases", "conversions",
			"offsiteconversions", "messagingconversationsstarted")
	}
	cols.revenue = find("purchasesconversionvalue", "websitepurchasesconversionvalue",
		"conversionvalue", "revenue", "purchasevalue")
	if cols.revenue < 0 {
		cols.revenue = findPrefix("purchasesconversionvalue")
	}
	return cols
}

var nonAlphanumeric = regexp.MustCompile(`[^a-z0-9]+`)

// normalizeHeader turns "Amount spent (USD)" into "amountspentusd" and
// strips a UTF-8 byte order mark some exports carry.
func normalizeHeader(h string) string {
	h = strings.TrimPrefix(h, "\ufeff")
	return nonAlphanumeric.ReplaceAllString(strings.ToLower(h), "")
}

// parseNumber accepts the shapes Meta exports: 1,234.56, $1,234.56,
// 12.3%, "-", and empty cells.
func parseNumber(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" || s == "—" {
		return 0
	}
	negative := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		negative = true
		s = s[1 : len(s)-1]
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '-':
			b.WriteRune(r)
		}
		// commas, currency symbols, %, spaces: dropped
	}
	v, err := strconv.ParseFloat(b.String(), 64)
	if err != nil {
		return 0
	}
	if negative {
		return -v
	}
	return v
}
