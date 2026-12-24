# ADR 0086: One row for one thing, and one colour for one meaning

- Status: accepted
- Date: 2026-12-23
- Builds on [ADR-0085](0085-screens-say-only-what-is-needed.md). Changes how
  [ADR-0052](0052-reviewed-batch-decisions.md)'s batch,
  [ADR-0070](0070-a-status-the-owner-reports.md)'s status and
  [ADR-0078](0078-a-plan-with-room-in-it.md)'s pace are shown, and none of what they decide.
- Asked for by the owner on 2026-12-23, who chose from sketches: all six designs, new colours for
  appointments, and for Home's and Rhythm's open questions to wait, because they need more work.

## Context

With the prose gone (ADR-0085), what was left on the screens was loose. A status took seven controls beside
Home's sentence. Each suggested time took three lines and two framed buttons, so eight solid buttons ran down
Plan. A night in the log took two lines and four buttons, and a list of sixty nights did not show that they
drift. Settings were boxes of uneven height, two to a line.

The colours said different things on different pages. Navy was forecast sleep on Home and recorded sleep on
Rhythm. An appointment was solid ink on Home and on the Week board, which at night made it the brightest thing
there, and the red that means now on Weeks ahead and in the assistant's strips.

## Decision

1. **One thing is one row**: what it is, when, what else differs from its neighbours, and what can be done
   to it, as words at the end. The first word is in ink and the rest are quieter. A framed button is kept
   for what a page is for.
2. **What a row holds opens under it**: its form, its history, the word typed before a deletion. Nothing is
   edited at the foot of a list, away from its row.
3. **A page's name, its views and its one action share a line.** So does everything it takes to add a task.
4. **A setting is in force when it is ticked.** What it records, sends or deletes is the line under its name,
   read before the box is. A state that cannot be read is said to be so, and never drawn as off. It is the same
   for a status that stands: whether links may show it, and how long it lasts, change that one there and then.
   Before, both were for the next one, and links went on showing a status whose tick had been taken off.
5. **The log draws its nights.** Each has a bar from midnight to midnight, on the computer and the phone, so
   that a list of nights shows the drift. A night left out of the forecast is drawn and not filled in.
6. **One colour has one meaning in every chart.** Sleep that happened is the strong colour, forecast sleep is
   the faint one, and hatched could go either way. Strong is dark on the light page and bright on the dark
   ones. An appointment is a quiet filled block with a firm edge, a time the owner accepted is outlined in ink,
   and a suggestion is dashed. The colours are named for that in `styles.css` (`--sleep-recorded`,
   `--sleep-forecast`, `--event-fill`, `--event-line`), and the phone's palette holds the same two blues.

## Consequences

- The reasons for a suggestion, and the assistant's own words about it, are not on Plan's row. The Week
  board's inspector has the reasons and the conversation has the words.
- Desktop activity no longer asks for a time zone. It is recorded in this computer's own.
- What no screen shows any more is no longer sent to the window: the assistant's words beside its suggestions,
  and when a suggestion, a request or a status was made.
- On the phone the button wanted next is still the filled one (ADR-0080). Each now keeps its own side.
- Left open by the owner, because they need more work: Home led by three figures in place of its sentence, and
  Rhythm on one page without tabs. Not yet answered: whether Data Sources belongs in Settings, whether small
  capitals suit tired eyes, and whether the assistant's menu should choose the model.
