# How the rules work

Deadwood's rules are plain on purpose. A media buyer should be able to
read a verdict, see the number behind it, and disagree. Every threshold
below is a command-line flag, because accounts differ.

Everything is judged against one number: **target cost per result**,
what one lead or purchase may cost. You set it with `--target-cpl` or
`--target-cpa`. Without it, Deadwood uses the account's average cost per
result and says so, which is a fallback, not a recommendation.

## Verdicts

### Pause (the deadwood)
Zero results after spending at least **2x the target** (`--deadwood-x`).
At that point the ad has had enough budget to produce two results at
target cost and produced none. The full spend counts as deadwood.
Confidence is high at 3x target or more.

### Trim
Cost per result above **1.8x target** (`--expensive-x`) over at least 2x
target in spend. The ad produces, but too expensively. Deadwood suggests
cutting budget about 30% and counts the **excess** — what those results
cost above target — separately from deadwood.

### Scale
Cost per result at least **15% under target** with at least **3 results**.
The results floor matters: one lucky conversion does not make a winner.
Suggested step is about **+20% budget at a time**, the standard move
that avoids resetting learning.

### Keep
Cost per result within about 15% of target with at least 2 results.
Doing its job. Leave it alone.

### Watch
Everything borderline, plus ads showing **creative fatigue**: frequency
at or above 2.5 and click-through rate down 25% or more in the second
half of the period versus the first. Fatigue needs a daily breakdown in
the export; without one, Deadwood cannot measure the trend and does not
guess.

### Too early
Not enough spend to judge, including zero-result ads that have not yet
spent 2x target. Deadwood would rather say "too early" than kill a test
on noise.

## Conversion lag: mature spend only

Zero conversions is not always zero intent. In lead generation the
result can land days after the click: the lead sits in a CRM, offline
conversions get imported in batches, or the attribution window is
longer than the export period. Judging that spend today pauses ads
whose results simply have not arrived yet.

Set `--lag-days` to your typical click-to-result lag, and Deadwood
judges zero-result ads on **mature spend** only: spend older than the
lag window, counted back from the last day in the export.

```bash
deadwood analyze export.csv --target-cpl 25 --lag-days 3
```

- An ad that crossed 2x target only inside the lag window is held as
  **Too early**, with the mature and recent spend shown separately.
  None of it counts as deadwood.
- An ad whose mature spend alone crossed 2x target with zero results
  still gets **Pause**. Lag explains recent spend, not old spend.
- This needs **Breakdown by Day** in the export. Without dates,
  Deadwood cannot age the spend and does not guess: the spend-only
  rule applies, exactly as before.
- Off by default (`--lag-days 0`), because lag is account-specific.
  Instant-result accounts (most e-commerce) should leave it off;
  long-cycle lead gen should set it to the real lag, not a hope.

The guardrail covers zero-result Pause verdicts. It does not yet
lag-adjust Trim: a cost per result can also look worse than it is
while results are still landing, so read Trim verdicts inside your
lag window with that in mind.

## Account score

Starts at 100. Deadwood and above-target excess as a share of spend pull
it down, and account findings (fragmentation, dead placements, fatigue,
no clear winner) subtract a few points each. It is a conversation
starter, not a grade from Meta.

## Budget moves

Pausing deadwood frees its full period spend. Trimming frees the
suggested 30% cut. Winners can absorb about **+20% of their period
spend each**; Deadwood allocates freed money to winners in proportion
to their size, up to that cap. Whatever is left is **held for new
creative tests** instead of being forced into winners, because pushing
a winner too hard is how winners stop winning.

## What Deadwood does not know

- Whether your tracking is correct. If the account recorded no results
  at all, Deadwood says to check the pixel / Conversions API first.
- Lead quality. A cheap lead that never buys is not cheap. If you track
  qualified leads or revenue downstream, judge targets against those.
- Attribution windows and view-through conversions beyond what the
  export contains. `--lag-days` covers the part you can measure:
  how long results take to land. It cannot see conversions that
  never reach the export at all.
- Your margins. Target cost per result is your number to set.

Deadwood proposes. You decide, in Ads Manager, like always.
