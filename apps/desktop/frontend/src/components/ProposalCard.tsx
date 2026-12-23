import { decisionButton, decisionLabel } from "../data/decisionWords";
import { useApprovals } from "../state/approvals";
import type { ChangeProposal, ProposalOrigin } from "../data/proposals";
import { blockWording } from "../utils/relativeTime";

// One suggested change, read in the order a person decides it: what, when,
// where that falls in their day, then accept or reject. That they are likely
// awake and free then is true of every suggestion, so no row says it; the Week
// board's inspector still does (ADR-0085).
//
// The card used to lead with a High/Medium/Low meter. ADR-0022 measured those
// buckets inverted on real history, and Home already keeps the label behind a
// disclosure for that reason; a proposal is no place to put it back on the
// surface.

// The planner's own suggestions are what the list is of, and need no label.
const originLabels: Record<ProposalOrigin, string> = {
  scheduler: "",
  assistant: "Suggested by your assistant",
  sync_conflict: "Two versions",
};

// A new time needs no more saying; the other two do.
const kindLabels: Partial<Record<ChangeProposal["kind"], string>> = {
  Move: "Moves a time you accepted",
  Reminder: "Reminder",
};

export function ProposalCard({ proposal }: { proposal: ChangeProposal }) {
  const { decide, busyProposalId, ready } = useApprovals();
  const busy = !ready || busyProposalId !== null;
  const label = [originLabels[proposal.origin], kindLabels[proposal.kind]]
    .filter(Boolean)
    .join(" · ");
  return (
    <article className="proposal-card" data-origin={proposal.origin}>
      <div className="proposal-heading">
        {label && <p>{label}</p>}
        <h3>{proposal.title}</h3>
      </div>
      <p className="proposal-change">
        <strong>{blockWording(proposal.startAt, proposal.endAt, proposal.to)}</strong>
        <small>{proposal.rhythmContext}</small>
        {proposal.from && <small>Currently {proposal.from}</small>}
      </p>
      <div className="approval-actions">
        <button
          className="button primary"
          type="button"
          disabled={busy}
          aria-label={decisionLabel("approved", proposal.title)}
          onClick={() => decide(proposal.id, "approved")}
        >
          {busyProposalId === proposal.id ? "Saving…" : decisionButton("approved")}
        </button>
        <button
          className="button secondary"
          type="button"
          disabled={busy}
          aria-label={decisionLabel("rejected", proposal.title)}
          onClick={() => decide(proposal.id, "rejected")}
        >
          {decisionButton("rejected")}
        </button>
      </div>
    </article>
  );
}
