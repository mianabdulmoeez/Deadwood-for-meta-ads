# Contributing to Deadwood

Thanks for looking. Deadwood is small and intends to stay that way:
standard library only, runs locally, no network calls, no ad account
access. Contributions that keep those properties are very welcome.

## Good first contributions

- A Meta export shape Deadwood misreads (anonymize it first: fake names,
  round numbers, no client data).
- A verdict you disagree with, with the numbers behind it. The rules in
  `docs/how-the-rules-work.md` should survive real media buyers.
- Google Ads or TikTok export column mappings, following the pattern in
  `internal/csvinput`.
- Report improvements that keep the HTML self-contained and offline.

## Before you open a pull request

```bash
gofmt -w .
go vet ./...
go test ./...
```

Add a test for any rule or parsing change. If you change a threshold,
update `docs/how-the-rules-work.md` in the same commit so the docs and
the code never disagree.

## Ground rules

- No dependencies. If it cannot be done with the standard library,
  open an issue first and make the case.
- No network calls, telemetry, or uploads. Local-only is the product.
- Never commit a real ad account export. Sample data must be invented.
