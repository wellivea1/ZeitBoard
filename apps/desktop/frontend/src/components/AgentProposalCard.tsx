import { proposalDecisionLabel } from "../data/decisionWords";
import {
  proposalAction,
  proposalDetail,
  proposalIsWaiting,
  proposalName,
  proposalSubject,
  type AgentProposal,
} from "../data/agentProposals";
import { useAgentProposals } from "../state/agentProposals";
import { lapseWording } from "../utils/relativeTime";
import { sentence } from "../utils/words";
import { DecideWords } from "./DecideWords";

// Something an assistant asked for that waits on this computer: a dose to
// record, a task to add, a status to report. It stays a question until the owner answers it:
// accepting makes their own record of it, declining makes nothing, and a day
// later it lapses (ADR-0051).

/** "Recording…", "Adding…", "Reporting…": what accepting is doing, while it does. */
function doing(proposal: AgentProposal) {
  const { action } = proposalAction(proposal);
  const stem = action.endsWith("e") ? action.slice(0, -1) : action;
  return `${sentence(stem)}ing…`;
}

function Decide({ proposal, now }: { proposal: AgentProposal; now: Date }) {
  const { decide, busyProposalId } = useAgentProposals();
  const { action } = proposalAction(proposal);
  return (
    <DecideWords
      title={proposalSubject(proposal)}
      label={(decision, subject) => proposalDecisionLabel(decision, action, subject)}
      doing={busyProposalId === proposal.proposalId ? doing(proposal) : undefined}
      disabled={busyProposalId !== null || !proposalIsWaiting(proposal, now.getTime())}
      onDecide={(decision) => void decide(proposal, decision)}
    />
  );
}

/** The row in Plan's list of what waits for a decision. */
export function AgentProposalCard({ proposal, now }: { proposal: AgentProposal; now: Date }) {
  return (
    <article className="decision-row" data-origin="assistant">
      <h3>{proposalName(proposal)}</h3>
      <p className="decision-when">{proposalDetail(proposal, now)}</p>
      <p>from the assistant, {lapseWording(proposal.expiresAt, now)}</p>
      <Decide proposal={proposal} now={now} />
    </article>
  );
}

/** The entry under Home's "Waiting on you", beside suggested times. */
export function AgentProposalEntry({ proposal, now }: { proposal: AgentProposal; now: Date }) {
  return (
    <article className="home-entry">
      <h3>{proposalName(proposal)}</h3>
      <p>{proposalDetail(proposal, now)}, from the assistant</p>
      <Decide proposal={proposal} now={now} />
    </article>
  );
}
