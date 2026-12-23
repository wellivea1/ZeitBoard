import { decisionState, type Decision } from "../data/decisionWords";
import type { BackendProposal } from "../data/backendProposals";
import { reviewIsPending, reviewStatus } from "../data/reviewQueue";
import { blockWording } from "../utils/relativeTime";
import { DecideWords } from "./DecideWords";

/**
 * A time the assistant suggested, on one row with the decision it waits for: a
 * shortcut to the same one-use-token queue as Plan. Nothing here changes a plan
 * by itself.
 */
export function AssistantSuggestion({
  proposal,
  busy,
  note,
  onDecide,
}: {
  proposal: BackendProposal;
  busy: boolean;
  /** Why the last decision on this row did not go as asked. */
  note?: string;
  onDecide: (proposal: BackendProposal, decision: Decision) => void;
}) {
  return (
    <ul className="answer-tasks" data-status={proposal.status}>
      <li>
        <span className="answer-task">
          <strong>{proposal.title}</strong>
          <small>{blockWording(proposal.startAt, proposal.endAt, proposal.window)}</small>
          {note && <small className="assistant-suggestion-note">{note}</small>}
        </span>
        {reviewIsPending(proposal) ? (
          <DecideWords
            title={proposal.title}
            disabled={busy}
            onDecide={(decision) => onDecide(proposal, decision)}
          />
        ) : (
          <span className="answer-decided">
            {decisionState(proposal.undoneHere ? "undone" : reviewStatus(proposal))}
          </span>
        )}
      </li>
    </ul>
  );
}
