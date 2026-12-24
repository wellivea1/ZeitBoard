# How well a real history would have been forecast

`zeitboard-history` replays a real sleep history and says how well ZeitBoard would have forecast it. Do
that before any change to the estimator. Nothing is uploaded, and nothing is kept.

Run it from `apps/desktop`, on the files as they came: a Google ZIP, a folder of Fitbit exports, or any
table with a start and an end ([ADR-0091](decisions/0091-files-of-nights-as-they-come.md)).

```powershell
go run ./cmd/zeitboard-history --zone America/New_York <export or folder>
```

`--zone` is where the nights were, for files that do not say. `--database` reads a copy of ZeitBoard's
own database instead; never the one in use. `--out` also writes the report to a file.

The report scores each forecast as it would have been made that morning: how far the sleep began from
the middle of its range, and how often it began inside it, for the next sleep and for each of the seven
ahead. The app says "likely" for four times in five, so a baseline hit rate far from 0.80 is a finding,
not a detail. A candidate that does not come nearer than "the last sleep, moved by the last ten nights'
drift" is not worth shipping.

## What stays private

Keep exports, databases and reports outside the repository or under its ignored `.cache/`. Never add
them to source control, fixtures, issues or CI. Only aggregate counts and error figures belong in
`verification.md`. Figures that describe the owner's rhythm and not the forecast, such as how long their
day is or how it moves, stay private too.

## Reading a printed chart

The owner's history before Fitbit exists only as handwritten Sleep Diary charts. They were measured from
scans, not recognised: the chart has labelled day rows on a 24-hour axis from 6 PM to 6 PM
([the format](https://sleepdiary.github.io/core/src/SpreadsheetGraph/),
[its renderer](https://github.com/sleepdiary/report/blob/6366ad62e3d2c9204084230a2a56609697eecff4/src/sleepdiary-report.js)).
What such a reading gives is an estimate, never an observed time. Anyone who does it again should know:

- **The printed hour lines are not evenly spaced**, by up to 42 minutes. Take their places from an empty
  grid of the same form and read times between them.
- **A row is not always a date.** A sleep that runs past 6 PM goes on in the next row, but in one
  stretch it went on in its own, and the rows after it are a day behind.
- **Three months end with the night the next month begins with.** It is one night; count it once.

Read so on 2026-12-23, for ADR-0084, the charts give 212 sleeps before Fitbit begins. On the eight nights
both recorded, starts and ends differ by 7 minutes median and 22 mean. Nights that both hold are for
measuring that difference only: the chart must not move a time the watch recorded.
