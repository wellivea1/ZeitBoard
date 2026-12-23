# ADR 0078: A plan with room in it

- Status: accepted
- Date: 2026-12-22
- Builds on [ADR-0018](0018-user-owned-flexible-tasks.md),
  [ADR-0056](0056-reaching-several-people.md) and
  [ADR-0067](0067-an-approved-proposal-becomes-the-tasks-time.md).
- Asked for by the owner on 2026-12-22, after an evaluation in which seven tasks were suggested back
  to back from 9:30 AM to 10 PM, "Call the dentist" last.

## Context

The planner took the earliest time each task fits, one after another. That fills the first waking day
from end to end, with nothing between two tasks, for someone whose sleep is already hard. It also knew
nothing of when a place is open. The scheduler had a "business hours" switch that no form offered, no
task stored, and that counted Saturday and Sunday as working days.

## Decision

1. **A task can say when it can be done.** `open_hours` are hours for each weekday, on the clock of
   the place that keeps them. They replace the scheduler's business-hours switch everywhere: the
   task contract, the assistant's planning context and both MCP endpoints.
2. **The form offers the hours already set up.** "Can be done" lists the people and places from
   Settings › Reaching people. The task keeps the hours, not the name: names stay on the owner's
   computer (ADR-0056), and the task still says when once that list changes.
3. **One reading of open hours.** `domain.OpenHours` turns them into stretches of time for Home's
   figure, the planner and the server alike.
4. **Suggestions follow a pace.** The owner picks one of three beside the suggestions:

   | Pace | Free on each side of anything busy | Most tasks in one waking day |
   |---|---|---|
   | Gentle | 30 minutes | 4 hours |
   | Steady, the default | 15 minutes | 6 hours |
   | Full | none | no limit |

   It is one choice, not four settings, because someone deciding this is often tired.
5. **Accepted times count toward the day**, so accepting one suggestion does not bring another into
   the time it leaves.
6. **A deadline comes before the pace.** A task that has to be finished by some time is planned in a
   fuller day, and then without a break, before it is left out.
7. **A task the pace leaves out says so** (`days_full`), and says what would give it a time.
8. **Suggestions start on a quarter of an hour**, and are listed in the order they come. The
   forecast's edges are not known to the minute.

## Consequences

- Tasks spread over several days. With no deadline, a task may be suggested for the day after
  tomorrow while today has time left.
- The pace is kept on this computer. The phone suggests nothing, so it does not need it.
- An assistant's proposal on the server keeps to open hours and to busy time, but not to the pace.

## Update, 2026-12-23: a suggestion from the assistant can still be accepted

The assistant's suggestions took the earliest free time, which while its owner is awake is now. Asked
at ten past three to "find 90 minutes for paperwork before Friday", it suggested ten past three, and
accepting it a minute later was refused: "That time has already begun."

- **It starts no sooner than it stops waiting**, fifteen minutes on, as the planner's own suggestions
  start when their half hour ends. It also starts on a quarter of an hour.
- **It is as long as the task.** An accepted time is the whole task (ADR-0067), so a shorter one could
  only be refused. The assistant now says how long the task takes, and that Plan changes it.
- **A time that is already waiting is named.** "A time that fits is already waiting for your answer in
  Plan" now says which time.
