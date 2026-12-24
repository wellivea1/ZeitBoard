// Words for the state of an estimate, shared by every view that shows one, so
// Home and Rhythm cannot describe the same estimate or the same refusal
// differently.

export type EstimateSource = "local" | "synced" | "fixture";

export interface Refusal {
  code: string;
  message: string;
}

export interface NextStep {
  title: string;
  body?: string;
  link?: { href: string; label: string };
}

export interface RefusalExplanation {
  /** What went wrong, in plain words, never the estimator's code. */
  sentence: string;
  /** The one step most likely to resolve it. */
  next: NextStep;
}

/** Said wherever what is shown is not the owner's. */
export const sampleDataLabel = "Sample data";

// The service says why there is no forecast in a sentence of its own, which
// every screen shows as it is. What to do about it depends on the reason.
export function explainRefusal(refusal: Refusal): RefusalExplanation {
  return { sentence: refusal.message, next: nextStep(refusal.code) };
}

function nextStep(code: string): NextStep {
  switch (code) {
    case "insufficient_data":
      return {
        title: "Add more nights",
        body: "Record tonight, or enter nights you remember.",
        link: { href: "#/log/sleep/add", label: "Add a past night" },
      };
    case "ambiguous_cycle_index":
      return {
        title: "Fill the gap",
        body: "Add any nights you remember from it, or keep recording.",
        link: { href: "#/log/sleep/add", label: "Add a past night" },
      };
    case "unsettled_rhythm":
      return {
        title: "Keep recording",
        body: "The forecast returns as your nights settle. A date or time typed wrongly can also cause this.",
        link: { href: "#/log/sleep", label: "Check recent nights" },
      };
    case "conflicting_observations":
      return {
        title: "Settle which is right",
        body: "Look at the nights that overlap in your sleep log.",
        link: { href: "#/log/sleep", label: "Open the sleep log" },
      };
    case "unsupported_input":
      return {
        title: "Check recent nights",
        body: "A date or time typed wrongly can cause this.",
        link: { href: "#/log/sleep", label: "Open the sleep log" },
      };
    default:
      return {
        title: "Look over your records",
        body: "Nothing saved has changed.",
        link: { href: "#/log/sleep", label: "Open the sleep log" },
      };
  }
}
