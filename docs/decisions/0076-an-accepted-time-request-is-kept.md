# ADR 0076: An accepted time request is kept, and checked first

- Status: accepted
- Date: 2026-12-22
- Builds on [ADR-0030](0030-visitor-time-requests.md),
  [ADR-0046](0046-unified-review-queue-and-exact-request-times.md),
  [ADR-0067](0067-an-approved-proposal-becomes-the-tasks-time.md) and
  [ADR-0068](0068-events-the-owner-adds.md).
- Asked for by the owner on 2026-12-22, after an evaluation walked a request from the link to the
  answer.

## Context

A visitor asked for 7 to 9 AM. The forecast had the owner asleep until between 7:35 and 9:45. The
card offered 7:00 to 7:30 and said nothing of it, though the form for the owner's own events does.
The owner accepted, and the visitor was told 7:00.

The owner's side then forgot. The agreed time was not on the week, on Home or among the tasks, and
the planner would have used it for something else. The history kept what was asked for, not what was
agreed. The portal's design had always said an approval "creates the ZeitBoard-owned block"; nothing
did.

On the visitor's side, the button after sending a request led to a form asking for a code shown only
on the page just left.

## Decision

1. **An accepted time becomes one of the owner's events** (ADR-0068), "Time with Sam". So it is on
   the week and on Home, it is busy time to the planner, it syncs, and it can be changed or deleted.
   It is named by the visitor's name for themself, or the owner's name for the link. Neither leaves
   the owner's devices and server.
2. **The computer that accepts adds it**, as it does for an assistant's proposal (ADR-0067). The
   event's id follows from the request's, so reading the answer again, or on another computer, makes
   no second event. One the owner deleted stays deleted. If it cannot be added, the owner is told the
   time and to add it themself.
3. **The server keeps the agreed block with the request**, encrypted as the request is, and gives it
   back to the owner's devices. The history shows it.
4. **A request is held against the day before it is answered.** The computer compares the time asked
   for with the predicted sleeps and the calendar. The pickers start at the first quarter of an hour
   the owner is likely awake and free. Picking a time that may be sleep, or that is taken, says so
   beside the pickers and does not stop the answer. With no forecast, or a date past it, that is
   said instead.
5. **Requests come first in the queue**, before anything the planner only suggests, because someone
   is waiting.
6. **The browser that asked remembers its request.** It opens the answer without the code, and the
   page behind the link says how the request stands. The secret is in no address any more.
7. **The visitor sees the waking times while choosing**, where the link shows them.

## Consequences

- Saying yes to someone no longer relies on the owner's memory.
- Deleting or moving the event tells the visitor nothing. The link has no way to take back an answer;
  the owner still tells them another way.
- A visitor who sends two requests from one browser is remembered for the latest. The other needs its
  code, as before.
