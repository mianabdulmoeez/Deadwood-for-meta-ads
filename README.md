# Deadwood for Meta Ads

**Cut the ads that spend money and produce nothing.**

Deadwood is a small local tool for media buyers and agencies. Export a CSV
from Meta Ads Manager, run Deadwood on your own computer, and get a cut
list: which ads to **pause**, which to **trim**, which winners deserve the
freed budget, and how much money is sitting in deadwood.

There is no website to sign up for, no ad account connection, and no
upload. Your export never leaves your machine, and Deadwood never touches
your ad account. You make every change yourself in Ads Manager.

## Try it in one minute

You need [Go](https://go.dev/dl/) 1.22 or newer. Then:

```bash
git clone https://github.com/mianabdulmoeez/deadwood-for-meta-ads.git
cd deadwood-for-meta-ads
go run ./cmd/deadwood demo --html report.html
```

That runs Deadwood on built-in sample data (two weeks, ten ads, the usual
suspects) and writes `report.html`, a self-contained report you open in
your browser. It works offline.

On the sample account, Deadwood finds **$1,384 of deadwood, 24.2% of
spend**, sitting in three ads with zero results, plus one ad buying leads
at 2.5x target cost, one fatiguing creative, and four winners worth
scaling. Freed budget: $1,646 per period.

## Use it on a real account

1. In Ads Manager, export at **ad level** as CSV, including Amount spent,
   Impressions, Link clicks, Frequency, and Results. Breakdown by **Day**
   if you want creative-fatigue checks. Full walkthrough:
   [docs/exporting-from-meta.md](docs/exporting-from-meta.md)
2. Run Deadwood with the cost one result may have:

```bash
# Lead generation, target $25 per lead
go run ./cmd/deadwood analyze export.csv --target-cpl 25 --html report.html

# E-commerce, target $40 per purchase, plus a spreadsheet cut sheet
go run ./cmd/deadwood analyze export.csv --target-cpa 40 --cut-sheet actions.csv
```

3. Work the cut list in Ads Manager: pause the Pause list, trim the Trim
   list, step winners up about 20% at a time.

Prefer a binary? Build one and put it anywhere:

```bash
go build -o deadwood ./cmd/deadwood
./deadwood analyze export.csv --target-cpl 25
```

Windows: `go build -o deadwood.exe ./cmd/deadwood`

## What you get

- **One decision per ad** - Pause, Trim, Scale, Watch, Keep, or Too
  early, each with the number behind it in plain English.
- **Deadwood total** - spend on ads that spent at least 2x the target
  cost of a result and produced none.
- **Conversion-lag guardrail** - set `--lag-days` to how long results
  take to land in your account (lead lag, offline CRM imports, a long
  attribution window), and zero-result ads are judged on mature spend
  only. Recent spend that may still convert cannot earn a Pause
  verdict on its own. Needs a daily breakdown in the export.
- **Creative fatigue flags** - frequency at or above 2.5 with CTR down
  25% or more in the second half of the period (needs a daily breakdown).
- **Account findings** - budget spread too thin to learn, placements
  spending with no results, no clear winner to scale.
- **Budget moves** - how much pausing and trimming frees, how much of it
  winners can absorb at +20% each, and how much to hold for new tests.
- **Three report formats** - terminal, self-contained HTML for clients,
  CSV cut sheet, plus JSON for scripts.

## The rules, in short

Deadwood is deliberately not a black box. Every threshold is documented
in [docs/how-the-rules-work.md](docs/how-the-rules-work.md) and adjustable
from the command line:

| Verdict | Rule of thumb |
|---|---|
| Pause | Zero results after spending 2x the target cost of one result |
| Trim | Cost per result above 1.8x target over real spend |
| Scale | Cost per result 15%+ under target with at least 3 results |
| Keep | Near target, doing its job |
| Watch | Borderline, or showing creative fatigue |
| Too early | Not enough spend to judge, and Deadwood says so |

One lucky conversion never makes a winner, and an ad that has barely
spent never gets killed. If the whole account recorded no results,
Deadwood tells you to check tracking instead of inventing a target.

## Flags

```text
--target-cpl 25        what one lead may cost (or --target-cpa for purchases)
--currency USD         currency for money formatting
--html report.html     self-contained HTML report, opens locally, works offline
--cut-sheet acts.csv   decisions as a spreadsheet
--json report.json     full report as JSON
--results-column NAME  pick the results column when the export has several
--deadwood-x 2         zero-result spend multiple of target that counts as deadwood
--expensive-x 1.8      cost-per-result multiple of target that counts as a trim
--max-deadwood-pct 10  exit 1 if deadwood exceeds this % of spend (scripts/CI)
--lag-days 3           conversion-lag window: judge zero-result ads on spend
                       older than this many days (needs Breakdown by Day)
```

Without a target flag, Deadwood judges against the account's own average
cost per result and says so in the report. Set a target for a real verdict:
an account can be uniformly too expensive.

## Project layout

```text
cmd/deadwood/          command-line entry point
internal/model/        shared types: rows, decisions, report
internal/csvinput/     Meta export parsing and column mapping
internal/analysis/     aggregation, decision rules, budget moves
internal/report/       terminal, HTML, and CSV renderers
internal/sample/       built-in demo data (embedded)
examples/              the same sample export, for browsing
docs/                  exporting guide and the rules in full
```

Standard library only. No dependencies to install, nothing phoning home.

## Development

```bash
go test ./...
go vet ./...
make demo    # build and run the sample, writing report.html
```

## Roadmap ideas

- Google Ads and TikTok export formats
- Week-over-week comparison of two exports
- Break-even ROAS mode for e-commerce accounts
- Optional Meta Marketing API connection, read-only, for people who
  would rather not export CSVs

Issues and pull requests are welcome. If Deadwood gives a verdict you
disagree with, open an issue with the (anonymized) numbers: the rules
should survive contact with real media buyers.

## License

MIT. See [LICENSE](LICENSE).

Deadwood is an independent open-source tool. It is not affiliated with,
endorsed by, or connected to Meta.
