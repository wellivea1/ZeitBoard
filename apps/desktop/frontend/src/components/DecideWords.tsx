import { decisionButton, decisionLabel, type Decision } from "../data/decisionWords";

/** Accept and Decline as two words at the end of a row, named for what they decide. */
export function DecideWords({
  title,
  disabled,
  onDecide,
}: {
  title: string;
  disabled: boolean;
  onDecide: (decision: Decision) => void;
}) {
  return (
    <span className="decide-words">
      {(["approved", "rejected"] as const).map((decision) => (
        <button
          type="button"
          data-decision={decision}
          disabled={disabled}
          aria-label={decisionLabel(decision, title)}
          onClick={() => onDecide(decision)}
          key={decision}
        >
          {decisionButton(decision)}
        </button>
      ))}
    </span>
  );
}
