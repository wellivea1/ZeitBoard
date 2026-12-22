export type ConfidenceLevel = "Low" | "Medium" | "High";

export interface OverviewData {
  fixtureMode: boolean;
  status: "estimated" | "empty" | "refused" | "unavailable";
  empty: boolean;
  refusal?: {
    code: string;
    message: string;
  };
  state: string;
  timeSinceWake: string;
  nextSleepWindow: { label: string };
  drift: { label: string };

  // Freshness is the shared core/freshness verdict on whether `state` may be
  // trusted at all. It is shown instead of the estimator's confidence, whose
  // levels ADR-0022 measured inverted on real history: how recent the evidence
  // is, and whether a claim is being withheld.
  freshness: {
    state: "current" | "stale" | "withheld";
    reason: string;
    explanation: string;
    ageLabel: string;
    trusted: boolean;
  };
  /**
   * What to know about this forecast, as every screen says it: that the last
   * sleeps began far from the rhythm, and what the forecast makes of it.
   */
  forecastNote?: string;
  /**
   * The way to an estimate while there is none: the nights that count so far
   * and how many it needs. Absent once estimated, and for a refusal that more
   * nights alone would not resolve.
   */
  progress?: {
    nights: number;
    needed: number;
  };
}

export type OverviewSource = "local" | "synced" | "fixture";

export interface OverviewResult {
  data: OverviewData;
  source: OverviewSource;
}

export const overviewUnavailable: OverviewData = {
  fixtureMode: false,
  status: "unavailable",
  empty: false,
  state: "No forecast just now",
  timeSinceWake: "Not known",
  nextSleepWindow: { label: "Not known" },
  drift: { label: "Not known" },
  freshness: {
    state: "withheld",
    reason: "service_unavailable",
    explanation: "Your records could not be read just now.",
    ageLabel: "",
    trusted: false,
  },
};
