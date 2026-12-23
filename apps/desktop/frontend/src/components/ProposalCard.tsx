import { useApprovals } from "../state/approvals";
import type { ChangeProposal, ProposalOrigin } from "../data/proposals";
import { blockWording } from "../utils/relativeTime";
import { DecideWords } from "./DecideWords";

// One suggested change, on one row in the order a person decides it: what, when,
// where that falls in their day, then accept or decline. That they are likely
// awake and free then is true of every suggestion, so no row says it; the Week
// board's inspector still does (ADR-0085).
//
// It used to lead with a High/Medium/Low meter. ADR-0022 measured those buckets
// inverted on real history, and Home already keeps the label behind a
// disclosure for that reason; a suggestion is no place to put it back on the
// surface.

// The planner's own new times are what the list is of, and need no label.
const originLabels: Record<ProposalOrigin, string> = {
  scheduler: "",
  assistant: "from the assistant",
  sync_conflict: "two versions",
};

export function ProposalCard({ proposal }: { proposal: ChangeProposal }) {
  const { decide, busyProposalId, ready } = useApprovals();
  const about = [
    proposal.kind === "Reminder" && "reminder",
    originLabels[proposal.origin],
    proposal.rhythmContext,
    proposal.from && `instead of ${proposal.from}`,
  ]
    .filter(Boolean)
    .join(", ");
  return (
    <article className="decision-row" data-origin={proposal.origin}>
      <h3>{proposal.title}</h3>
      <p className="decision-when">{blockWording(proposal.startAt, proposal.endAt, proposal.to)}</p>
      <p>{about}</p>
      <DecideWords
        title={proposal.title}
        doing={busyProposalId === proposal.id ? "Saving…" : undefined}
        disabled={!ready || busyProposalId !== null}
        onDecide={(decision) => void decide(proposal.id, decision)}
      />
    </article>
  );
}
