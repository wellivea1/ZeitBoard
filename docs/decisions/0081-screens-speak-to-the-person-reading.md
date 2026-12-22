# ADR 0081: Screens speak to the person reading them

- Status: accepted
- Date: 2026-12-22
- Builds on [ADR-0022](0022-local-sleep-import-and-real-history-validation.md) and
  [ADR-0029](0029-availability-portal-foundation.md).

- Asked for by the owner on 2026-12-22: "address all instances of awkward language, context leaking
  into the UI, etc."

## Context

The screens used the project's own words for its parts: observations, projections, revisions,
proposals, placements, context markers, the queue, the backend. Some sentences named a mechanism
("the store is locked"), and an error from the server could reach the screen as
`HTTP 403: {"error":…}`. A provider's code name stood beside the assistant's name, and deleting a
share link asked for its id to be typed.

The person using ZeitBoard should not have to learn how it is built. This matters more at three in
the afternoon after four hours of sleep than it would otherwise.

## Decision

1. **One set of words.** The table below is what screens, the visitor page, reports, notifications
   and the phone say. The words on the left stay in code, contracts and documents.

   | In the code | On a screen |
   |---|---|
   | estimate, projection | forecast |
   | observation, interval, episode | night, nap, sleep |
   | predicted sleep or waking window | likely asleep, likely awake |
   | uncertain boundary | could go either way |
   | proposal; approve, reject; expired, pending | suggestion; accept, decline; lapsed, waiting |
   | placement | accepted time |
   | context marker | disruption |
   | suppress, exclude | leave out |
   | backend; enroll | your server; connect |
   | local store, local service | this computer |

2. **An error is a sentence written for the owner, or it is not shown.** It says what happened and,
   where there is something to do, what. The window shows an error from Go only when it reads as a
   sentence (`ownerSentence` in `wailsBridge.ts`); a lowercase clause, as Go writes for a log, goes to
   the console and the screen says its own words for what failed. The computer turns a server's
   refusal into a sentence by its kind (`backend_errors.go`) and never repeats the server's text. It
   tells a server that is down from one whose certificate it does not trust.
3. **A suggested time is named by its task**, from the planner or from an assistant alike. A task
   this computer does not hold is called that, not by its id.
4. **What a visitor reads gives nothing away and claims no more than is known.** The page never says
   why nothing is shown. Times from the forecast are written to the quarter hour, rounded inward, so
   the page never offers waking time the forecast does not; to the minute they claimed an exactness
   the page goes on to deny.
5. **Words with one meaning stay.** "Enrollment secret" is what the owner's own server prints, a
   file's fields are named as the file names them, and a clinician's report says "self-reported" and
   "sleep-onset drift", which are the clinician's words.
6. **A test keeps it so.** `TestNoScreenShowsAnInternalWord` (`core/codequality`) reads the sentences
   in the Go code, the window, the visitor page and the phone's screens, and fails on a word from the
   left of the table. What is written for an assistant's model or a terminal is listed there as exempt.

## Consequences

- The labels in `testdata/v1/rhythm.json` and `calendar-event-set.json` changed with their producers.
- `core/medication` holds the words for when a dose fell beside sleep, because the server accepts
  only those from a computer and the two had to agree on more than a pattern.
- The test finds words, not awkwardness. Reading the screens is still the only check on that.
- `AGENTS.md` now asks for the words on the left in code and documents only.
