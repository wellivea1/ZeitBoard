# ADR 0084: A forecast at the person's own pace

- Status: accepted; measured on the owner's history
- Date: 2026-12-23
- Builds on [ADR-0022](0022-local-sleep-import-and-real-history-validation.md),
  [ADR-0069](0069-one-reading-of-the-records.md),
  [ADR-0075](0075-a-forecast-across-a-night-that-broke-the-count.md) and
  [ADR-0079](0079-weeks-ahead.md), whose forecasts it replaces.
- Asked for by the owner on 2026-12-23: "There is real data you can use here to test prediction
  accuracy. Perhaps that will be a better stress test."

## Context

ADR-0075 and ADR-0079 were measured on simulated sleepers and waited for the owner's nights. Those
nights were replayed as mornings: each forecast made from the nights before it, by the app's own code,
and read as Home reads it.

- **Home's sentence held barely more than half the time.** Sleep began inside "likely to begin
  between" on 56% of mornings.
- **The forecast lost to arithmetic.** It missed the next sleep by 1.8 hours typically. "The same time
  as last night" missed by 1.6, and last night moved by the last ten nights' drift by 1.3.
- **More nights made it worse**: 1.3 hours with seven on record, 1.9 with twenty-one.
- **The backtest had not shown it.** Its hit rate, 0.80, counted a sleep that began anywhere in the
  forecast sleep, fifteen hours wide.

The forecast was a straight line through three weeks, read on. That is right for a rhythm that keeps
to a line with noise about it, as the simulated ones did. Real nights wander. When a sleep begins late,
most of the lateness stays; the line took it for noise and expected the next one back where it had been.
Two more things showed. Sleep can move on faster from some hours of the day than from others, and after a
long sleep the next one begins later. (How far, on whose nights, is not written here.)

## Decision

1. **The next sleep is counted on from the last one**, from its middle, not read off a line.
2. **The pace is learned by the hour of the day**, from up to a year of the person's nights: one slow
   and one fast side to the day, as much as the nights bear out. With few nights, or a rhythm the hour
   has no say in, there is none.
3. **How much of a night's surprise stays is the person's own**, from a tenth to all of it. So is how
   the pace changes: slowly, or at once, as when a treatment that held for months stops working. Eight
   combinations are followed through the nights by a Kalman filter, and their forecasts averaged by
   how well each explains the nights. Nobody sets anything, and with few nights the answer is the
   middle of the road.
4. **Ranges are measured, from the first week on.** From each of the latest 120 nights the forecast
   that would have been made is made again and held against what followed. The range at each distance
   is the one that would have held **four times in five**. Over the second week that grows to **nine in
   ten**, and nothing there is narrower than the pace's own spread. In the first weeks of a record that
   spread, with some added, stands in for forecasts not yet made.
5. **"Likely" means four times in five** wherever ZeitBoard says it. Home says so, and Rhythm, where
   "How this is worked out" leads, says how.
6. **How sure a forecast is comes from how near the last ones came**: high within an hour, medium
   within two, on the same four in five.
7. **A forecast window carries when it is likely to begin and to end** (`Begins`, `Ends`), to the
   minute. Home, the planner and the shared page had worked that back out of the windows' widths.
8. **The line stays as a description.** Rhythm still draws it, and "how your sleep moves" is still its
   slope. What an odd night does to the count is still ADR-0075's, and it refuses what it refused.
9. **The backtest counts a hit only inside the range that was given**, and reports each distance.
10. The algorithm version is `own-pace/v4`.

## Measured on the owner's nights

Settings were compared on the Fitbit nights before and after the start of 2023, and none was kept that
helped on one side only. Then the method was fixed, and the handwritten charts of March to October 2021
were read for the first time (212 sleeps; `owner-history-validation.md` says how). They are the fairest
test here.

Sleep begins inside the range, how far off its middle is typically, and one time in ten:

| | Sleeps ahead | Line, `/v3` | Own pace, `/v4` |
|---|---:|---|---|
| Fitbit, October 2021 to April 2024 | 1 | 56%, 1.8 h, 5.8 h | 80%, 1.0 h, 2.5 h |
| | 3 | 59%, 2.3 h, 8.0 h | 80%, 1.5 h, 3.9 h |
| | 7 | 64%, 3.3 h, 12.6 h | 78%, 2.4 h, 7.6 h |
| Handwritten charts, not seen before | 1 | 60%, 1.4 h, 4.6 h | 84%, 0.8 h, 2.4 h |
| | 3 | 58%, 2.1 h, 5.4 h | 79%, 1.4 h, 3.5 h |
| | 7 | 57%, 3.3 h, 7.8 h | 83%, 2.3 h, 5.1 h |

What Home called likely waking time, over three days, was waking time 99, 98 and 98% of the time; it
had been 97, 94 and 92%, of fewer hours. The range for the next sleep is as wide as it was, about four
hours.

**Weeks ahead** (ADR-0079) reaches about a week for the owner, and no method tried reached further
honestly. Of the days it calls right for nine to five in the second week, 97% of the hours were waking
time. Its second-week ranges held 72% of the time, less than they promise: they are only shown after a
calm spell, and calm spells end. No rule tried removed that.

## Measured on simulated sleepers

Sixty of each kind, on the next sleep and the seventh: how far off, typically.

| | `/v3` | `/v4` |
|---|---|---|
| Steady, two weeks on record | 0.27 h, 0.35 h | 0.32 h, 0.56 h |
| Steady, three months | 0.27 h, 0.31 h | 0.26 h, 0.38 h |
| Wandering, three months | 1.46 h, 2.20 h | 1.18 h, 1.99 h |
| Held by the night, three months | 2.34 h, 4.59 h | 0.87 h, 2.03 h |
| A rhythm that came loose, 3 to 9 nights since | 4.56 h, 10.59 h | 1.87 h, 5.88 h |
| 10 to 20 nights since | 1.07 h, 1.72 h | 0.56 h, 1.27 h |
| 21 to 35 nights since | 0.41 h, 0.50 h | 0.52 h, 1.04 h |

Tests hold the forecast to two things on seven kinds of made-up rhythm: it comes at least as near as
counting on from the last sleep, and sleep begins and ends inside its ranges as often as it says.

## Considered

- **Wider ranges about the same line.** They would hold, at twice the width, and leave the forecast
  worse than arithmetic.
- **Last night plus the recent drift.** Nearly as good for the next sleep and simple to say. It is
  well behind from the third sleep on, and for anyone whose clock is steadier than their bedtime.
- **A fixed three weeks of "recent pace"** in place of a pace that can change. As good on the owner's
  nights, and slow to follow a rhythm that comes loose.
- **More detail to the hour of the day**, and a sleep length that depends on it. Neither came nearer.

## Consequences

- A forecast takes about 30 ms to make from a year of nights, where it took under one.
- Someone with a perfectly steady rhythm is forecast a little less closely in their first two weeks.
- It rests on one person's history and on made-up ones. It starts from no hour effect and the middle
  of the road, so what is particular to the owner has to be found again in anyone else's nights.
- A forecast's ranges can narrow or widen from one night to the next as the past ones are held against
  what happened. That is them working.
