# Examples

`sample-meta-ads.csv` is an invented two-week export from a fictional
lead-generation account: ten ads, daily rows, placements included. It is
the same data behind `deadwood demo`, kept here so you can read the
input format without running anything.

It contains, on purpose:

- Two clear winners and two more worth scaling
- Three ads spending with zero results (the deadwood)
- One ad buying leads at 2.5x target cost
- One creative wearing out: frequency climbing, CTR falling
- One test too new to judge

Run Deadwood on it:

```bash
go run ./cmd/deadwood analyze examples/sample-meta-ads.csv --target-cpl 25 --html report.html
```

Never commit a real client export to a public repo. The `.gitignore`
blocks CSV files outside this folder and the embedded sample.
