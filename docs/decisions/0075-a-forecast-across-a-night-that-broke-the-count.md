# ADR 0075: A forecast across a night that broke the count

- Status: accepted; measured on the owner's history 2026-12-23. How the next sleeps are forecast is
  now [ADR-0084](0084-a-forecast-at-the-persons-own-pace.md)'s.
- Date: 2026-12-22
- Builds on [ADR-0022](0022-local-sleep-import-and-real-history-validation.md) and
  [ADR-0069](0069-one-reading-of-the-records.md).
- Asked for by the owner on 2026-12-22, after an evaluation found one very late night still took
  the forecast away.

## Context

One sleep postponed by ten hours, with every night on record, stopped the forecast for about six
nights. The gaps on either side of it are no whole number of cycles, so the count stopped there and
waited for seven nights after it (ADR-0069, decision 5). Someone with Non-24 has such nights often:
a morning appointment, a flight, an illness.

What the person saw made it worse. Home said to "fill the gap" and "add the nights in between",
though none was missing. Rhythm hid every recorded night. Each task said to "add at least seven
principal sleep entries", to someone with thirty.

Two more faults came to light on the way:

- Drawing the rhythm counted the cycles a second time, across the gap the estimate had just left
  behind. From the seventh night after such a gap, and until it left the window, the Rhythm screen,
  the clinical report and the server's rhythm route failed with an index out of range.
- Of two sleeps that begin within one cycle the longer is taken for it (ADR-0069, decision 6).
  Someone who sleeps ten hours late, and the next day at their usual time, begins both within
  sixteen hours, and the one taken could be the late one.

## Decision

1. **Nothing that gave a forecast gives a different one.** The new step runs only where the fit
   would be refused. Everywhere else the estimate is the same to the nanosecond.
2. **An odd night is set aside when the rhythm resumes.** If the nights around it keep one rhythm,
   within 0.16 of a cycle, they are fitted without it. At most three nights in a row are set aside,
   and at least six must keep the rhythm for each one. Confidence is then at most medium.
3. **When the newest sleeps keep new times, the forecast allows for both.** Whether one late sleep
   moved the rhythm cannot be known the next day. The nights before say how long a cycle is; the
   nights since say where in it the person now is. The forecast reaches from the old time to the
   new one, and each further night at the new times halves the doubt. Confidence is low for the
   first two nights and at most medium after that. From the seventh night they are fitted alone, as
   before.
4. **The forecast says so.** The estimate carries how far the sleeps moved and for how many nights
   (`Shift`), and one sentence about it (`estimation.ForecastNote`), which Home, the phone and the
   assistant's facts all give in the same words. The companion contract carries it as `note`.
5. **A jump is not a gap.** A gap with no room for another night has its own refusal,
   `unsettled_rhythm`, and says nothing is missing. `ambiguous_cycle_index` is kept for a gap that
   can hide nights. Two sleeps with one start are `conflicting_observations`.
6. **A refusal is a sentence for the person whose records these are**, written once, in the
   estimator. No screen quotes "the estimator's words" any more.
7. **Recorded nights are always shown.** Rhythm draws them with or without a forecast: every main
   sleep and nap since the start of the window, each piece of a broken night where it was slept,
   and the nights the fit left out.
8. **The drift chart draws the estimate's own fit**, and steps where the rhythm moved.
9. The algorithm version is `theil-sen-sleep-start/v3`.

## Measured on simulated sleepers

Rhythms of 24.5 to 27.5 hours with three levels of night-to-night noise, half of them with long
naps labelled as main sleep, were run through both versions: undisturbed, and disturbed in thirteen
ways. That is 52,248 nights in all.

- **The same:** version 2 gave a forecast on 41,892 nights. Version 3 gave the identical one on
  every one of them.
- **Nights without a forecast, in the week after the disturbance:**

  | | Version 2 | Version 3 |
  |---|---:|---:|
  | One night 10 hours late | 67% | 0% |
  | One night 12 hours late | 66% | 0% |
  | Every night since 10 hours late | 66% | 0% |
  | Every night since 10 hours early | 61% | 0% |
  | Three nights at odd hours, then back | 37% | 0% |
  | Ten nights with no record | 86% | 0% |
  | Sleep with no rhythm at all | 85% | 80% |

- **The added forecasts are no worse than the rest.** Over all version 2 forecasts, sleep began
  within the predicted sleep window 84% of the time, and 2.7% of the hours called awake were slept
  through. For the added ones, by nights since the disturbance:

  | | Error, median | Allowed either way | In the window | "Awake" wrong |
  |---|---:|---:|---:|---:|
  | The same day | 4.7 h | 6.3 h | 90% | 4.7% |
  | 1 night | 2.0 h | 3.3 h | 92% | 1.3% |
  | 2 nights | 1.2 h | 2.1 h | 91% | 1.2% |
  | 3 nights | 0.8 h | 1.5 h | 90% | 0.9% |

The simulated sleepers are assumptions about irregular sleep, not data.

## Measured on the owner's history

Run 2026-12-23 on 1,030 sleeps from March 2021 to April 2024. As decided, it changes nothing but the
mornings that had no forecast: ten of those fifteen now have one, and the rest are as they were.

| | Forecasts | Refusals | Coverage | Median error | Mean error | P90 error |
|---|---:|---:|---:|---:|---:|---:|
| Version 2 | 1,005 | 15 | 0.985 | 1.74 h | 2.43 h | 5.47 h |
| Version 3 | 1,015 | 5 | 0.995 | 1.74 h | 2.43 h | 5.48 h |

## Consequences

- A morning appointment no longer costs a week of forecasts.
- The first forecast after such a night is wide on purpose: up to about twelve hours. It is right to
  say "between 1 AM and 1 PM" when that is what the records support.
- The backtest scores a forecast that allows for a move by the cycle it was made for.
