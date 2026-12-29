# Changelog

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
