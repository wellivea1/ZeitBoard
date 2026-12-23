import { decisionButton, decisionState } from "../data/decisionWords";
import type { BackendProposal } from "../data/backendProposals";
import { reviewIsPending, reviewStatus } from "../data/reviewQueue";

/**
 * A time the assistant suggested, with the decision it waits for: a shortcut to
 * the same one-use-token queue as Plan. Nothing here changes a plan by itself.
 */
export function AssistantActionCard({
  proposal,
  busy,
  note,
  onDecide,
}: {
  proposal: BackendProposal;
  busy: boolean;
  /** Why the last decision on this card did not go as asked. */
  note?: string;
  onDecide: (proposal: BackendProposal, decision: "approved" | "rejected") => void;
}) {
  return (
    <article className="assistant-action-card" data-status={proposal.status}>
      <header>
        <strong>{proposal.title}</strong>
      </header>
      <p>{proposal.window}</p>
      {proposal.reasonLabels.length > 0 && (
        <div className="proposal-reasons">
          <span className="task-chip">{proposal.reasonLabels.join(" · ")}</span>
        </div>
      )}
      {note && <p className="assistant-action-note">{note}</p>}
      <footer>
        <a href="#/plan/tasks">View in Plan</a>
        {reviewIsPending(proposal) ? (
          <>
            <button
              className="button secondary"
              type="button"
              disabled={busy}
              onClick={() => onDecide(proposal, "rejected")}
            >
              {decisionButton("rejected")}
            </button>
            <button
              className="button primary"
              type="button"
              disabled={busy}
              onClick={() => onDecide(proposal, "approved")}
            >
              {decisionButton("approved")}
            </button>
          </>
        ) : (
          <span className="task-chip">
            {decisionState(proposal.undoneHere ? "undone" : reviewStatus(proposal))}
          </span>
        )}
      </footer>
    </article>
  );
}
