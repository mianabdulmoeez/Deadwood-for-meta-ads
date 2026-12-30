// Package model holds the shared data types for Deadwood.
//
// The flow is deliberately simple:
//
//	CSV export -> []Row -> analysis.Report -> terminal / HTML / JSON / CSV
//
// Everything runs on the user's own machine. No ad account connection,
// no upload, no network calls anywhere in this project.
package model

import "time"

// Row is one line of a Meta Ads Manager export. Exports broken down by
// day or placement produce several rows per ad; analysis aggregates them.
type Row struct {
	Date        string
	Campaign    string
	AdSet       string
	Ad          string
	Placement   string
	Spend       float64
	Impressions float64
	Reach       float64
	Frequency   float64
	Clicks      float64
	Results     float64
	Revenue     float64
}

// Config controls the decision rules. TargetCostPerResult is the number
// the whole report is judged against: what one lead or purchase may cost.
type Config struct {
	// TargetCostPerResult in account currency. Zero means "use the
	// account's own average cost per result", which is a fallback, not
	// a recommendation: an account can be uniformly too expensive.
	TargetCostPerResult float64
	Currency            string
	// DeadwoodMultiplier: an ad with zero results is called deadwood
	// once it has spent this many times the target. Default 2.
	DeadwoodMultiplier float64
	// ExpensiveMultiplier: cost per result above target*this is a trim.
	// Default 1.8.
	ExpensiveMultiplier float64
	// MinResultsToScale guards against calling an ad a winner on one
	// lucky conversion. Default 3.
	MinResultsToScale float64
	// LagDays is the conversion-lag window: how many days results
	// typically take to land after the click (lead lag, offline CRM
	// imports, a long attribution window). Zero-result ads are judged
	// on mature spend only: spend older than this window. Spend inside
	// the window may still convert, so it cannot earn a Pause verdict
	// on its own. Zero (the default) turns the guardrail off and keeps
	// the original spend-only rule. Needs a daily breakdown in the
	// export; without dates there is nothing to age.
	LagDays int
}

// WithDefaults fills zero fields with the documented defaults.
func (c Config) WithDefaults() Config {
	if c.Currency == "" {
		c.Currency = "USD"
	}
	if c.DeadwoodMultiplier <= 0 {
		c.DeadwoodMultiplier = 2
	}
	if c.ExpensiveMultiplier <= 0 {
		c.ExpensiveMultiplier = 1.8
	}
	if c.MinResultsToScale <= 0 {
		c.MinResultsToScale = 3
	}
	return c
}

// Verdict is the one decision Deadwood makes about each ad.
type Verdict string

const (
	VerdictPause    Verdict = "Pause"     // deadwood: spent enough, produced nothing
	VerdictTrim     Verdict = "Trim"      // producing, but far above target cost
	VerdictWatch    Verdict = "Watch"     // borderline or showing fatigue
	VerdictKeep     Verdict = "Keep"      // near target, leave it alone
	VerdictScale    Verdict = "Scale"     // below target with enough results
	VerdictTooEarly Verdict = "Too early" // not enough spend to judge
)

// AdSummary is one ad aggregated over the whole export period.
type AdSummary struct {
	Campaign      string  `json:"campaign"`
	AdSet         string  `json:"ad_set"`
	Ad            string  `json:"ad"`
	Spend         float64 `json:"spend"`
	Impressions   float64 `json:"impressions"`
	Clicks        float64 `json:"clicks"`
	Results       float64 `json:"results"`
	Revenue       float64 `json:"revenue,omitempty"`
	Frequency     float64 `json:"frequency"`
	CTR           float64 `json:"ctr_percent"`
	CPC           float64 `json:"cpc"`
	CPM           float64 `json:"cpm"`
	CostPerResult float64 `json:"cost_per_result"`
	ROAS          float64 `json:"roas,omitempty"`
	Days          int     `json:"days"`
	// FirstDate and LastDate are the earliest and latest dated rows
	// for this ad, when the export was broken down by day.
	FirstDate string `json:"first_date,omitempty"`
	LastDate  string `json:"last_date,omitempty"`
	// MatureSpend is spend older than the conversion-lag window
	// (Config.LagDays) relative to the export period end. With no lag
	// window set, or no dates in the export, it equals Spend.
	MatureSpend float64 `json:"mature_spend,omitempty"`
	// CTRChangePercent compares the second half of the period with the
	// first half when daily rows are available. Negative means the ad
	// is wearing out. Zero when it cannot be measured.
	CTRChangePercent float64 `json:"ctr_change_percent,omitempty"`
}

// Decision pairs an ad with its verdict and the plain-English reason.
type Decision struct {
	Ad              AdSummary `json:"ad"`
	Verdict         Verdict   `json:"verdict"`
	Reason          string    `json:"reason"`
	Action          string    `json:"action"`
	Confidence      string    `json:"confidence"` // high | medium | low
	WastedSpend     float64   `json:"wasted_spend"`
	BudgetChangePct float64   `json:"suggested_budget_change_percent,omitempty"`
}

// Finding is an account-level observation, not tied to a single ad.
type Finding struct {
	Kind     string  `json:"kind"`
	Severity string  `json:"severity"` // high | medium | low
	Title    string  `json:"title"`
	Detail   string  `json:"detail"`
	Amount   float64 `json:"amount,omitempty"`
}

// Rollup is a campaign- or placement-level total.
type Rollup struct {
	Name          string  `json:"name"`
	Spend         float64 `json:"spend"`
	Results       float64 `json:"results"`
	CostPerResult float64 `json:"cost_per_result"`
	SharePercent  float64 `json:"share_of_spend_percent"`
}

// Move is one suggested budget reallocation.
type Move struct {
	ToAd   string  `json:"to_ad"`
	Amount float64 `json:"amount"`
	Note   string  `json:"note"`
}

// Reallocation describes what to do with the money freed by pausing
// deadwood and trimming expensive ads.
type Reallocation struct {
	FreedBudget    float64 `json:"freed_budget"`
	ToWinners      float64 `json:"to_winners"`
	HoldForTesting float64 `json:"hold_for_testing"`
	Moves          []Move  `json:"moves"`
}

// Totals are the account-level numbers for the period.
type Totals struct {
	Spend         float64 `json:"spend"`
	Impressions   float64 `json:"impressions"`
	Clicks        float64 `json:"clicks"`
	Results       float64 `json:"results"`
	Revenue       float64 `json:"revenue,omitempty"`
	CostPerResult float64 `json:"cost_per_result"`
	Ads           int     `json:"ads"`
	Campaigns     int     `json:"campaigns"`
	AdSets        int     `json:"ad_sets"`
	Rows          int     `json:"rows"`
	PeriodStart   string  `json:"period_start,omitempty"`
	PeriodEnd     string  `json:"period_end,omitempty"`
}

// Report is the complete result of one analysis run.
type Report struct {
	GeneratedAt         time.Time    `json:"generated_at"`
	SourceFile          string       `json:"source_file"`
	Currency            string       `json:"currency"`
	TargetCostPerResult float64      `json:"target_cost_per_result"`
	TargetSource        string       `json:"target_source"` // "you set it" | "account average"
	Totals              Totals       `json:"totals"`
	Score               int          `json:"score"`
	Grade               string       `json:"grade"`
	DeadwoodSpend       float64      `json:"deadwood_spend"`
	DeadwoodPercent     float64      `json:"deadwood_percent_of_spend"`
	ExcessSpend         float64      `json:"excess_spend_above_target"`
	Decisions           []Decision   `json:"decisions"`
	Findings            []Finding    `json:"findings"`
	Campaigns           []Rollup     `json:"campaigns"`
	Placements          []Rollup     `json:"placements,omitempty"`
	Reallocation        Reallocation `json:"reallocation"`
}
