# ADR 0079: Weeks ahead

- Status: accepted; measured on the owner's history 2026-12-23, and its ranges since then are
  [ADR-0084](0084-a-forecast-at-the-persons-own-pace.md)'s: decisions 1 and 2 describe the first version.
- Date: 2026-12-22
- Builds on [ADR-0022](0022-local-sleep-import-and-real-history-validation.md),
  [ADR-0034](0034-operational-outlook.md),
  [ADR-0056](0056-reaching-several-people.md) and
  [ADR-0069](0069-one-reading-of-the-records.md).
- Asked for by the owner on 2026-12-22, as the feature an evaluation found missing: nothing answered
  "which week should I book the dentist?"

## Context

The forecast gives seven cycles. The Week screen ends in "Beyond the forecast", and that is where
appointments are made. Someone with Non-24 offered "Tuesday the 13th" has to carry their own drift
forward in their head, or agree and find out later.

Carrying the windows on as they are does not work. They widen by the same amount every cycle, and by
the fourth week allow about eight hours either way for anyone, however steady their rhythm. In
simulation a steady rhythm was still within two hours then, and one that wanders was not within ten.

## Decision

1. **The rhythm is carried on for up to 45 cycles** (`EstimateAhead`). The first seven are the
   estimate's own, to the nanosecond, so this page and Home cannot differ about this week.
2. **How sure it is that far out is measured on the person's own nights.** From each of their latest
   180 nights the forecast that would have been made then is made again, and held against the nights
   that followed. The range at each distance is the size that held 85% of those errors. It never
   narrows with distance, and is never narrower than at the end of the first week.
3. **Records speak only for distances they hold three times over.** Forecasts made on neighbouring
   nights are wrong together, so many nights are not many trials. Past that, the range widens as
   steeply as the first week's does, and the page says it is cautious and why.
4. **It stops when it has nothing left to say**: when less than six hours between two forecast sleeps
   are clear of both. The page names the day.
5. **Plan › Weeks ahead** draws each day as a row from midnight to midnight, with likely sleep and the
   time that could go either way as Home draws them, and the hours asked about as an outlined box. The
   hours are those of the people and places already set up. A sentence gives the runs of days that
   fit, and each row says its own.
6. **What is booked past the first week is held against it too.** An appointment in likely sleep says
   so while there is time to move it.
7. **It is withheld as Home is**, on records too old to say where in the cycle the person is now.

## Measured on simulated sleepers

Three kinds of rhythm, 24.4 to 26.5 hours, 150 nights on record and 40 sleepers of each kind: hours a
day called likely waking, and how many of those were slept through.

| Week | Steady | Ordinary | Wandering |
|---|---|---|---|
| 1 | 11.8 h, 0.0% | 11.4 h, 0.9% | 10.1 h, 3.2% |
| 2 | 11.8 h, 0.0% | 10.2 h, 1.5% | 3.9 h, 6.4% |
| 3 | 11.9 h, 0.1% | 8.2 h, 3.0% | none |
| 4 | 11.8 h, 0.3% | 5.0 h, 2.6% | none |
| 5 | 11.4 h, 0.5% | 2.9 h, 3.2% | none |
| 6 | 9.3 h, 0.9% | 1.3 h, 3.3% | none |

A test holds each week to at most 10%. The simulated sleepers are assumptions, not data.

## Measured on the owner's history

It did not hold. The ranges for the second week held two times in three, not 85%, and the first week's,
which it took over from the estimate, 59%. A real rhythm changes in ways the simulated ones did not.
ADR-0084 replaced the forecast behind both. On the owner's nights the page now reaches about a week.
Of the days it calls right for nine to five in the second, 97% of the hours are waking time.

## Consequences

- The page asks for hours on file at Settings › Reaching people. It starts with the usual working week.
- Someone whose rhythm wanders sees one or two weeks. That is what can be known.
