# ADR 0091: Files of nights, read as they come

- Status: accepted
- Date: 2026-12-23
- Supersedes the import boundary and the converters of
  [ADR-0022](0022-local-sleep-import-and-real-history-validation.md). Its backtest gate stands.
- Builds on [ADR-0073](0073-a-night-recorded-away-from-home.md), [ADR-0086](0086-one-row-for-one-thing.md)

## Context

The window took only ZeitBoard's own two formats. Someone with years of Fitbit nights needed a command
line to convert them, and one row in a thousand that could not be read stopped the other 999. An import
could not be taken back except night by night. This is the second row of the setup, and for anyone
without an Android phone it is the only way to a forecast in the first sitting.

## Decision

1. **A file is read as it came.** `core/sleepfile` opens Google's ZIP without unpacking it, a folder
   someone unpacked, several parts at once, or one file out of them. It opens only what is named like a
   file of sleep.
2. **It knows four kinds**: Fitbit's `sleep-*.json` and its older monthly CSV, Google Health's
   `UserSleeps_*` tables, what ZeitBoard itself exports, and any other table with a start and an end.
   The first and third are described by others, not by Google. A layout that is not as expected is
   refused with a sentence, never guessed at.
3. **A table is shown as it is read.** ZeitBoard guesses the columns, the order of day and month, and
   whether a lone date is of falling asleep or of waking, by trying what makes nights that do not
   overlap. It shows its guess on the first three lines, and only what the table leaves open is asked.
4. **Time zones.** Fitbit writes none, so the window asks where the person was, with days spent
   elsewhere. Those nights keep that clock, as a night away does. When the clocks went back, how long the
   sleep lasted says which hour was meant.
5. **What reads comes in, and the rest is listed.** Nothing is kept until the counts have been seen.
6. **A night that is here already stays out**, by its time and not by a name: any that shares more than
   half of itself with one here. The phone and an export of the same watch do not double each other.
7. **A file comes in whole and goes whole.** Undo deletes its nights, with the changes made to them, here
   and on every device. The file's name is kept until the last of its nights is gone.
8. **Nights on paper are typed**, a line each, and are logged like any other.
9. **The command line keeps one job**: saying how well a real history would have been forecast. It reads
   the same files through the same code.

## Consequences

- The CSV template, the review ledger and the converters are gone, with `needs_review` and the rest of
  their vocabulary. A finished ledger still reads, as a table.
- A sleep longer than a day, or that ends before it begins, is listed and left out.
- The same file brought in on two computers before they next sync comes twice. Overlapping reports
  already count as one sleep.
- Checked against the owner's real exports, read only: the same 819 sleeps as the old converter, naps
  included, and nothing unread. Google's newer tables and an export made this year still have to be
  seen for real.
- Garmin's, Oura's and Apple's own exports are not read. Their nights come through Health Connect, or as
  a table.
