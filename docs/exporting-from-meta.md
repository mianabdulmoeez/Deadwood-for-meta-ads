# Exporting your data from Meta Ads Manager

Deadwood reads a CSV export. It never connects to your ad account, so
this export is the whole integration. It takes about a minute.

## Steps

1. Open **Ads Manager** and pick the ad account.
2. Go to the **Ads** tab. Ad level gives Deadwood the most to work with.
   Ad set or campaign level also works, with coarser decisions.
3. Set the date range. The last **14 or 30 days** is a good window:
   long enough to judge, recent enough to act on.
4. Click **Columns → Customize columns** and make sure these are on:
   - Amount spent
   - Impressions
   - Reach
   - Frequency
   - Link clicks
   - Results
   - Cost per result
5. Optional but recommended: **Breakdown → By time → Day**. Daily rows
   let Deadwood spot creative fatigue (CTR falling as frequency climbs).
   A **Placement** breakdown also works and adds dead-placement findings.
6. Click **Reports → Export table data** and choose **CSV**.
7. Run Deadwood on the downloaded file:

```bash
deadwood analyze ~/Downloads/export.csv --target-cpl 25 --html report.html
```

Use `--target-cpa` instead of `--target-cpl` if a result is a purchase.
The target is what one result may cost for the account to make sense.
If you do not set one, Deadwood judges against the account average and
labels it as such.

## Notes and gotchas

- **Several result columns?** If your export has Results, Leads, and
  Purchases side by side, Deadwood uses Results, because that is what
  the campaign was optimized for. Pick another with
  `--results-column "Leads"`.
- **Currency.** Amounts are read as plain numbers. Pass `--currency`
  (USD, EUR, GBP, PKR, AED, SAR, INR, and others) so reports format
  money correctly.
- **Privacy.** The CSV stays on your computer. Deadwood makes no network
  calls, and the HTML report it writes has no external assets. You can
  run it with Wi-Fi off.
- **Client data.** If you send the HTML report to a client, it contains
  campaign and ad names and spend figures from the export. Check it
  before sending, the same as any report.
