// Package sample embeds a realistic two-week Meta Ads export so anyone
// can try Deadwood before exporting their own data:
//
//	deadwood demo --target-cpl 25 --html report.html
//
// The data is invented. It contains the usual suspects on purpose: two
// winners, three ads spending with no results, one expensive ad, one
// fatiguing creative, and one test that is too new to judge. The same
// file is in examples/sample-meta-ads.csv for browsing on GitHub.
package sample

import _ "embed"

//go:embed sample.csv
var CSV string
