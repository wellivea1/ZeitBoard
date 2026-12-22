# ADR 0080: The phone records sleep and ticks off tasks

- Status: accepted
- Date: 2026-12-22
- Builds on [ADR-0020](0020-task-sync-revisions.md),
  [ADR-0038](0038-android-companion-cache-and-erasure.md),
  [ADR-0048](0048-medication-and-marker-sync.md),
  [ADR-0070](0070-a-status-the-owner-reports.md),
  [ADR-0073](0073-a-night-recorded-away-from-home.md) and
  [ADR-0074](0074-choices-that-travel-between-devices.md).
- Asked for by the owner on 2026-12-22, after an evaluation found the phone could show a night and
  correct it, but not record one.

## Context

The computer has two buttons for a night: "I am going to sleep" and "I woke up". The phone is what
lies by the bed, and had neither. Without a watch that writes to Health Connect, a night could be
recorded only by getting up and going to the computer, or by remembering it later.

The phone listed the owner's tasks and could not mark one done, so a list looked at while out had to
be brought up to date at home.

At Android's largest text the five words along the bottom ran into each other and "Settings" was cut
off.

## Decision

1. **The Now screen has the same two buttons**, once the phone is connected to the owner's server.
   The one wanted next is the large one: before sleep "I am going to sleep", and after it "I woke
   up".
2. **The rules are the computer's** (`core/quicklog`). A tap marks a time and records nothing. Waking
   3 to 14 hours later records the night. Anything else is asked about with both times filled in: no
   mark, a short sleep that may be a nap, a long one, or a mark more than 20 hours old, when "now"
   says nothing about when they woke. "I am still up" takes the mark back.
3. **The mark stays on the phone**, survives a restart, and is not sent anywhere. The computer's own
   mark is its own; whichever device records the night, both have it after a sync.
4. **The night is an ordinary observation**, manual and reported by the owner, in the home zone, with
   the phone's clock beside it when they are away. `testdata/v1/sync-android-tapped-sleep.json` is
   one of each, made by the phone's tests and read by the server's. A watch's record of the same
   night is already merged with it (ADR-0069).
5. **It shows at once.** The dial draws it and the screen says it is recorded before the server has
   answered.
6. **"Set my status with the sleep buttons" now applies on the phone too.** It travelled between
   computers, and the phone kept it without showing it (ADR-0074).
7. **A task is ticked off by adding a revision** that changes the status and nothing else, including
   fields this phone does not show. If the task changed elsewhere before the tick was sent, the tick
   is put on top of that change rather than beside it as a conflict. A ticked task keeps its place in
   the list until the screen is left, so the next one does not slide under the finger.
8. **Large text takes a second row.** The bottom bar measures its words and uses two rows when one
   does not hold them. Keys and choices move to the next line whole. The words inside the dial stop
   growing at one and a half times, because the dial cannot grow with them.

## Consequences

- Disconnecting, or changing server, drops what has not been sent. The screen now says how many
  things that is and to sync first.
- The phone still makes no forecast without the owner's server. The estimator stays in one place,
  and the screen says plainly where the forecast is worked out.
- Adding or editing a task, and accepting a time for it, stay on the computer.

## Not decided here

- Working out the forecast on the phone, which would mean running the shared Go core on Android
  rather than writing it again.
- A widget or a watch tile for the two buttons.
