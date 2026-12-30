# Changelog

## 0.2.0

- Conversion-lag guardrail: `--lag-days N` judges zero-result ads on
  mature spend only (spend older than the lag window), so recent
  spend whose leads may not have landed yet cannot earn a Pause
  verdict on its own. Held ads read as Too early with the mature and
  recent spend shown, and none of their spend counts as deadwood.
  Needs a daily breakdown in the export; off by default, so existing
  reports are unchanged.

## 0.1.0

First release.

- Analyze a Meta Ads Manager CSV export locally and give every ad one
  decision: Pause, Trim, Scale, Watch, Keep, or Too early.
- Deadwood total: spend on ads with zero results past 2x target cost.
- Creative fatigue flags from daily breakdowns (frequency and CTR trend).
- Account findings: budget fragmentation, dead placements, no winner.
- Budget reallocation plan: freed money to winners at +20% each, the
  rest held for new creative tests.
- Terminal, self-contained HTML, CSV cut sheet, and JSON reports.
- Built-in sample account via `deadwood demo`.
- Standard library only; no network calls; no ad account connection.
