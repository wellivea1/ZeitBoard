import { proposalIsWaiting } from "../data/agentProposals";
import { AgentProposalEntry } from "./AgentProposalCard";
import { DecideWords } from "./DecideWords";
import { MedicationQuickTaps } from "./MedicationQuickTaps";
import type { DiaryDay } from "../data/homeLead";
import type { MedicationEventInput, MedicationsData } from "../data/medications";
import { useApprovals } from "../state/approvals";
import { useApprovalQueue } from "../state/approvalQueue";
import { useAgentProposals } from "../state/agentProposals";
import { blockWording } from "../utils/relativeTime";

// Home's three columns, set like a printed page: what is waiting on you, what
// is in the diary, and the doses to record. Each is a list under a small-caps
// title and a rule; nothing is boxed.

function plural(count: number, one: string, many: string) {
  return `${count} ${count === 1 ? one : many}`;
}

export function NeedsYou() {
  const approvals = useApprovals();
  const agent = useAgentProposals();
  const { breakdown, pendingCount, ready, incomplete, now: queueNow } = useApprovalQueue();
  const now = new Date();
  // What an assistant asked for lapses within a day, so it comes first.
  const waitingHere = agent.data.pending.filter((item) => proposalIsWaiting(item, queueNow));
  const shownHere = waitingHere.slice(0, 3);
  const shown = approvals.pending.slice(0, 3);
  const others = [
    breakdown.requests > 0 && {
      key: "requests",
      title: plural(breakdown.requests, "time request", "time requests"),
      link: "Answer",
    },
    breakdown.conflicts > 0 && {
      key: "conflicts",
      title: plural(
        breakdown.conflicts,
        "task changed on two devices",
        "tasks changed on two devices",
      ),
      link: "Choose",
    },
    breakdown.assistant > 0 && {
      key: "assistant",
      title: plural(
        breakdown.assistant,
        "suggestion from the assistant",
        "suggestions from the assistant",
      ),
      link: "Review",
    },
    waitingHere.length > shownHere.length && {
      key: "agent",
      title: plural(
        waitingHere.length - shownHere.length,
        "more from the assistant",
        "more from the assistant",
      ),
      link: "Review",
    },
  ].filter(Boolean) as { key: string; title: string; link: string }[];
  const more = Math.max(0, approvals.pending.length - shown.length);
  const nothing = shown.length === 0 && shownHere.length === 0 && others.length === 0;

  return (
    <section className="home-column" aria-labelledby="waiting-title">
      <h2 id="waiting-title" className="section-title">
        Waiting on you
        {pendingCount > 0 && <span className="count">{pendingCount}</span>}
      </h2>
      {shownHere.map((proposal) => (
        <AgentProposalEntry proposal={proposal} now={now} key={`agent-${proposal.proposalId}`} />
      ))}
      {shown.map((proposal) => (
        <article className="home-entry" key={proposal.id}>
          <h3>{proposal.title}</h3>
          <p>{blockWording(proposal.startAt, proposal.endAt, proposal.to, now)}</p>
          <DecideWords
            title={proposal.title}
            disabled={approvals.busyProposalId !== null}
            onDecide={(decision) => void approvals.decide(proposal.id, decision)}
          />
        </article>
      ))}
      {others.map((item) => (
        <article className="home-entry" key={item.key}>
          <h3>{item.title}</h3>
          <span className="row-words">
            <a href="#/plan/tasks" aria-label={`${item.link} in Plan: ${item.title}`}>
              {item.link}
            </a>
          </span>
        </article>
      ))}
      {more > 0 && (
        <a className="home-more" href="#/plan/tasks">
          {plural(more, "more suggestion", "more suggestions")} in Plan
        </a>
      )}
      {nothing && (
        <p className="home-empty">
          {!ready
            ? "Checking…"
            : incomplete
              ? "Some sources could not be checked."
              : "Nothing is waiting on you."}
        </p>
      )}
      {agent.decisionError && (
        <p className="home-empty" role="alert">
          {agent.decisionError}
        </p>
      )}
      <p role="status" className="sr-only">
        {agent.announcement}
      </p>
    </section>
  );
}

// A diary not yet read, or one that could not be, is not an empty one.
export function Diary({
  days,
  canAddEvent = false,
}: {
  /** Undefined while the calendar is read; null when it could not be. */
  days: DiaryDay[] | null | undefined;
  /** Whether events can be added here: in the desktop app, not its preview. */
  canAddEvent?: boolean;
}) {
  return (
    <section className="home-column" aria-labelledby="diary-title">
      <h2 id="diary-title" className="section-title">
        In the diary
      </h2>
      {!days || days.length === 0 ? (
        <p className="home-empty">
          {days === undefined
            ? "Checking…"
            : days === null
              ? "The calendar could not be read just now."
              : "Nothing is fixed in the next three days."}
        </p>
      ) : (
        days.map((day) => (
          <div className="diary-day" key={day.key}>
            <h3>{day.label}</h3>
            <ul>
              {day.entries.map((entry) => (
                <li key={entry.key} data-kind={entry.kind}>
                  <span className="diary-time">{entry.time}</span>
                  <span>{entry.title}</span>
                  {entry.note && <em>{entry.note}</em>}
                </li>
              ))}
            </ul>
          </div>
        ))
      )}
      <p className="home-more-row">
        <a className="home-more" href="#/plan/week">
          Open the week
        </a>
        {canAddEvent && (
          <a className="home-more" href="#/plan/week/add-event">
            Add an event
          </a>
        )}
      </p>
    </section>
  );
}

export function Doses({
  data,
  busy,
  available,
  onLog,
}: {
  /** Undefined while they are read; null when they could not be. */
  data: MedicationsData | null | undefined;
  busy: boolean;
  available: boolean;
  onLog: (input: MedicationEventInput) => Promise<void>;
}) {
  const active = (data?.medications ?? []).filter((medication) => medication.active);
  return (
    <section className="home-column" aria-labelledby="doses-title">
      <h2 id="doses-title" className="section-title">
        Doses and notes
      </h2>
      {active.length > 0 ? (
        <MedicationQuickTaps
          medications={data?.medications ?? []}
          available={available}
          busy={busy}
          onLog={onLog}
        />
      ) : (
        <p className="home-empty">
          {data === undefined ? (
            "Checking…"
          ) : data === null ? (
            "Your medications could not be read just now."
          ) : (
            <>
              No medications listed. <a href="#/log/medications">Add one in Log</a>.
            </>
          )}
        </p>
      )}
      <a className="home-more" href="#/log/context">
        Note an unusual day
      </a>
    </section>
  );
}
