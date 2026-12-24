import { decisionButton, decisionLabel, type Decision } from "../data/decisionWords";

/** Accept and Decline as two words at the end of a row, named for what they decide. */
export function DecideWords({
  title,
  label = decisionLabel,
  doing,
  disabled,
  onDecide,
}: {
  title: string;
  /** The accessible name, where it is not a suggested time that is decided. */
  label?: (decision: Decision, title: string) => string;
  /** What accepting is doing, in place of its word while it does. */
  doing?: string;
  disabled: boolean;
  onDecide: (decision: Decision) => void;
}) {
  return (
    <span className="row-words">
      {(["approved", "rejected"] as const).map((decision) => (
        <button
          type="button"
          data-quiet={decision === "rejected" || undefined}
          disabled={disabled}
          aria-label={label(decision, title)}
          onClick={() => onDecide(decision)}
          key={decision}
        >
          {(decision === "approved" && doing) || decisionButton(decision)}
        </button>
      ))}
    </span>
  );
}
