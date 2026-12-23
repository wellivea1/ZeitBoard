import { decisionButton, decisionDone, decisionLabel, decisionState } from "../data/decisionWords";
import { Fragment, useState } from "react";
import { AgentProposalCard, AgentProposalHistoryRow } from "./AgentProposalCard";
import { BatchReview } from "./BatchReview";
import { PlanningPaceControl } from "./PlanningPaceControl";
import { ProposalCard } from "./ProposalCard";
import { TaskConflictCard, TaskConflictHistoryCard } from "./TaskConflictCard";
import { VisitorRequestCard } from "./VisitorRequestCard";
import { useApprovals } from "../state/approvals";
import { useBackendProposals } from "../state/backendProposals";
import { useAgentProposals } from "../state/agentProposals";
import { proposalIsWaiting } from "../data/agentProposals";
import { useVisitorRequests } from "../state/visitorRequests";
import { useApprovalQueue } from "../state/approvalQueue";
import { reviewIsPending, reviewStatus } from "../data/reviewQueue";
import type { BackendProposal } from "../data/backendProposals";
import { blockWording } from "../utils/relativeTime";

// Every change waiting for the owner's decision, in one list beside the tasks
// it is about.
//
// This used to be its own Approvals tab, with five filter chips and a
// paragraph on how each origin was stored, while Tasks showed the first
// suggestion again under "Proposed times". Adding a task and accepting its
// time were two screens apart. The decision now sits directly under the task
// list that produced it; each card still says where it came from, and each
// origin keeps its own authority and decision path.

function SyncedProposalCard({
  proposal,
  busy,
  onDecide,
}: {
  proposal: BackendProposal;
  busy: boolean;
  onDecide: (proposal: BackendProposal, decision: "approved" | "rejected") => void;
}) {
  return (
    <article className="proposal-card" data-origin="assistant">
      <div className="proposal-heading">
        <p>Suggested by your assistant</p>
        <h3>{proposal.title}</h3>
      </div>
      <p className="proposal-change">
        <strong>{proposal.window}</strong>
        {proposal.answer && <small>{proposal.answer}</small>}
      </p>
      {proposal.reasonLabels.length > 0 && (
        <p className="proposal-reasons">{proposal.reasonLabels.join(" · ")}</p>
      )}
      <p className="proposal-meta">
        {proposal.createdLabel} · {proposal.expiresLabel}
      </p>
      <div className="approval-actions">
        <button
          className="button primary"
          type="button"
          disabled={busy || !reviewIsPending(proposal)}
          aria-label={decisionLabel("approved", proposal.title)}
          onClick={() => onDecide(proposal, "approved")}
        >
          {decisionButton("approved")}
        </button>
        <button
          className="button secondary"
          type="button"
          disabled={busy || !reviewIsPending(proposal)}
          aria-label={decisionLabel("rejected", proposal.title)}
          onClick={() => onDecide(proposal, "rejected")}
        >
          {decisionButton("rejected")}
        </button>
      </div>
    </article>
  );
}

const distinct = (
  message: string | undefined,
  index: number,
  all: (string | undefined)[],
): message is string => Boolean(message) && all.indexOf(message) === index;

// A decision that failed is the owner's to know at once. A source that could
// not be checked, such as the server while its machine is off, is routine: it
// is said once, calmly, with what the queue still shows.
function QueueErrors() {
  const local = useApprovals();
  const backend = useBackendProposals();
  const visitor = useVisitorRequests();
  const agent = useAgentProposals();
  const failed = [
    local.error,
    backend.decisionError,
    visitor.decisionError,
    agent.decisionError,
  ].filter(distinct);
  const unchecked = [
    backend.data.status === "error" ? backend.data.message : "",
    visitor.data.status === "error" ? visitor.data.message : "",
    agent.data.status === "error" ? agent.data.message : "",
  ].filter(distinct);
  return (
    <>
      {failed.map((message) => (
        <p className="approval-error" role="alert" key={message}>
          {message}
        </p>
      ))}
      {unchecked.length > 0 && (
        <p className="plan-empty" role="status">
          {unchecked.join(" ")} Anything waiting there appears here once it answers.
        </p>
      )}
    </>
  );
}

/**
 * Fetches what the server has not sent yet. In the queue that is offered while
 * something further back still waits for an answer; what is only older belongs
 * to the past decisions.
 */
function ShowMore({ of }: { of: "waiting" | "past" }) {
  const backend = useBackendProposals();
  const visitor = useVisitorRequests();
  const { now } = useApprovalQueue();
  const sources = [
    {
      waitingMore: (count: number) => `Show more of the assistant's suggestions (${count} waiting)`,
      older: "Show older suggestions from the assistant",
      unseen:
        backend.data.pendingCount -
        backend.data.proposals.filter((item) => reviewIsPending(item, now)).length,
      data: backend.data,
      busy: backend.loading || backend.loadingOlder || backend.busyProposalId !== null,
      loading: backend.loadingOlder,
      load: backend.loadOlder,
      error: backend.loadOlderError,
    },
    {
      waitingMore: (count: number) => `Show more time requests (${count} waiting)`,
      older: "Show older time requests",
      unseen:
        visitor.data.pendingCount -
        visitor.data.requests.filter((item) => reviewIsPending(item, now)).length,
      data: visitor.data,
      busy: visitor.loading || visitor.loadingOlder || visitor.busyId !== null,
      loading: visitor.loadingOlder,
      load: visitor.loadOlder,
      error: visitor.loadOlderError,
    },
  ].filter(
    ({ data, unseen }) =>
      data.status !== "off" && data.pagination.hasMore && unseen > 0 === (of === "waiting"),
  );
  if (sources.length === 0) return null;
  return (
    <div className="synced-proposal-pagination">
      {sources.map((source) => (
        <Fragment key={source.older}>
          {source.error && <p role="alert">{source.error}</p>}
          <button
            className="button secondary compact"
            type="button"
            disabled={source.busy || source.data.status !== "ok"}
            onClick={() => void source.load()}
          >
            {source.loading
              ? "Loading more…"
              : of === "waiting"
                ? source.waitingMore(source.unseen)
                : source.older}
          </button>
        </Fragment>
      ))}
    </div>
  );
}

export function DecisionQueue() {
  const local = useApprovals();
  const backend = useBackendProposals();
  const visitor = useVisitorRequests();
  const agent = useAgentProposals();
  const summary = useApprovalQueue();
  const [announcement, setAnnouncement] = useState("");
  const [reviewing, setReviewing] = useState(false);
  const remotePending = backend.data.proposals.filter((item) => reviewIsPending(item, summary.now));
  const requests = visitor.data.requests.filter((item) => reviewIsPending(item, summary.now));
  const waitingHere = agent.data.pending.filter((item) => proposalIsWaiting(item, summary.now));
  // Suggested times are planned together, so several can be reviewed together.
  const reviewTogether = reviewing && local.pending.length > 0;
  const now = new Date(summary.now);
  const loaded =
    local.taskConflicts.length +
    waitingHere.length +
    local.pending.length +
    remotePending.length +
    requests.length;

  return (
    <section className="decision-queue" aria-labelledby="decision-title">
      <div className="plan-section-head">
        <h2 id="decision-title">
          Needs your decision
          {summary.pendingCount > 0 && <span className="count">{summary.pendingCount}</span>}
        </h2>
        {local.source === "fixture" && <span className="task-chip">Sample data</span>}
        {!reviewTogether && local.pending.length > 1 && (
          <button
            className="button ghost compact"
            type="button"
            disabled={!local.ready || local.busyProposalId !== null}
            onClick={() => setReviewing(true)}
          >
            Review {local.pending.length} suggestions together
          </button>
        )}
      </div>
      <QueueErrors />
      {(local.pending.length > 0 || local.unplaced.length > 0) && <PlanningPaceControl />}
      {!summary.ready && <p role="status">Loading…</p>}
      {summary.ready && loaded === 0 && !summary.incomplete && (
        <p className="plan-empty">
          Nothing is waiting for you. New tasks get a suggested time here.
        </p>
      )}
      {loaded > 0 && (
        <div className="proposal-stack">
          {local.taskConflicts.map((conflict) => (
            <TaskConflictCard conflict={conflict} key={conflict.reviewToken} />
          ))}
          {/* Someone is waiting on these, so they come before anything the planner
              only suggests. */}
          {requests.map((request) => (
            <VisitorRequestCard request={request} key={`visitor-${request.proposalId}`} />
          ))}
          {waitingHere.map((proposal) => (
            <AgentProposalCard proposal={proposal} now={now} key={`agent-${proposal.proposalId}`} />
          ))}
          {reviewTogether && <BatchReview onClose={() => setReviewing(false)} />}
          {!reviewTogether &&
            local.pending.map((proposal) => (
              <ProposalCard proposal={proposal} key={`local-${proposal.id}`} />
            ))}
          {remotePending.map((proposal) => (
            <SyncedProposalCard
              proposal={proposal}
              busy={backend.busyProposalId !== null || backend.data.status !== "ok"}
              key={`backend-${proposal.proposalId}`}
              onDecide={(item, decision) => {
                void backend
                  .decide(item, decision)
                  .then((result) =>
                    setAnnouncement(
                      result.status === "ok"
                        ? decisionDone(decision, item.title)
                        : (result.message ??
                            "ZeitBoard could not tell whether your answer was recorded. It checks again shortly."),
                    ),
                  );
              }}
            />
          ))}
        </div>
      )}
      <ShowMore of="waiting" />
      {local.unplaced.length > 0 && (
        <ul className="unplaced-list" aria-label="Tasks without a suggested time">
          {local.unplaced.map((item) => (
            <li key={item.title}>
              <strong>{item.title}</strong>
              <span>{item.reason}</span>
              <small>{item.nextAction}</small>
            </li>
          ))}
        </ul>
      )}
      <p role="status" className="sr-only">
        {announcement || visitor.announcement || agent.announcement}
      </p>
    </section>
  );
}

export function DecisionHistory() {
  const local = useApprovals();
  const backend = useBackendProposals();
  const visitor = useVisitorRequests();
  const agent = useAgentProposals();
  const summary = useApprovalQueue();
  // An assistant's proposal approved here is also this computer's accepted
  // time, which can be undone; it is listed once, as that.
  const decidedHere = new Set(local.decided.map((proposal) => proposal.id));
  const backendHistory = backend.data.proposals.filter(
    (item) => !reviewIsPending(item, summary.now) && !decidedHere.has(item.proposalId),
  );
  const visitorHistory = visitor.data.requests.filter(
    (item) => !reviewIsPending(item, summary.now),
  );
  // A proposal that lapsed while the list was open reads as history too.
  const agentHistory = [
    ...agent.data.pending
      .filter((item) => !proposalIsWaiting(item, summary.now))
      .map((item) => ({ ...item, state: "expired" as const })),
    ...agent.data.history,
  ];
  const total =
    local.decided.length +
    local.taskConflictHistory.length +
    backendHistory.length +
    visitorHistory.length +
    agentHistory.length;

  return (
    <details className="decision-history">
      <summary>Past decisions {summary.ready && <span className="count">{total}</span>}</summary>
      <p className="plan-empty">You can undo what you decided on this computer.</p>
      <div className="approval-decision-list">
        {local.decided.map((proposal) => (
          <div key={`local-${proposal.id}`}>
            <span className="decision-state" data-decision={proposal.status}>
              {decisionState(proposal.status)}{" "}
            </span>
            <div>
              <strong>{proposal.title}</strong>
              <span title={proposal.to}>
                {blockWording(proposal.startAt, proposal.endAt, proposal.to, new Date(summary.now))}
              </span>
              <small>
                {proposal.origin === "assistant" ? "Assistant" : "Planner"} ·{" "}
                {proposal.createdLabel}
              </small>
            </div>
            <button
              className="button secondary compact"
              type="button"
              disabled={!local.ready || local.busyProposalId !== null || !proposal.canUndo}
              aria-label={`Undo your answer on ${proposal.title}`}
              onClick={() => void local.undo(proposal.id)}
            >
              {local.busyProposalId === proposal.id ? "Undoing…" : "Undo"}
            </button>
          </div>
        ))}
        {backendHistory.map((proposal) => (
          <div key={`backend-${proposal.proposalId}`}>
            <span
              className="decision-state"
              data-decision={proposal.undoneHere ? "undone" : proposal.status}
            >
              {decisionState(proposal.undoneHere ? "undone" : reviewStatus(proposal, summary.now))}
            </span>
            <div>
              <strong>{proposal.title}</strong>
              <span>{proposal.window}</span>
              <small>
                Assistant · {proposal.createdLabel} · {proposal.expiresLabel}
              </small>
            </div>
          </div>
        ))}
        {agentHistory.map((proposal) => (
          <AgentProposalHistoryRow
            proposal={proposal}
            now={new Date(summary.now)}
            key={`agent-${proposal.proposalId}`}
          />
        ))}
        {visitorHistory.map((request) => (
          <div key={`visitor-${request.proposalId}`}>
            <span className="decision-state" data-decision={request.status}>
              {decisionState(reviewStatus(request, summary.now))}
            </span>
            <div>
              <strong>
                {request.handle || "Visitor"} · {request.linkLabel}
              </strong>
              <span>
                {request.decidedLabel
                  ? `Agreed: ${request.decidedLabel}`
                  : `Asked for: ${request.windowLabel}`}
              </span>
              <small>
                {request.createdLabel} · {request.expiresLabel}
              </small>
            </div>
          </div>
        ))}
      </div>
      {local.taskConflictHistory.map((item) => (
        <TaskConflictHistoryCard item={item} key={item.reviewToken} />
      ))}
      <ShowMore of="past" />
      {/* Said only once every source has answered, as the queue above does. */}
      {summary.ready && !summary.incomplete && total === 0 && (
        <p className="plan-empty">No decisions yet.</p>
      )}
    </details>
  );
}
