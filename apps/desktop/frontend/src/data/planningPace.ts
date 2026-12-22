import { notifyCalendarDataChanged } from "./calendar";
import { findWailsMethod, type WailsRoot } from "./wailsBridge";

// How full the planner may make a day (ADR-0078): a break between suggestions
// and a most for one waking day, chosen together as one pace.

export type PaceName = "gentle" | "steady" | "full";

export const paces: { name: PaceName; label: string; words: string }[] = [
  {
    name: "gentle",
    label: "Gentle",
    words: "Half an hour between tasks, and up to 4 hours of them in a waking day.",
  },
  {
    name: "steady",
    label: "Steady",
    words: "15 minutes between tasks, and up to 6 hours of them in a waking day.",
  },
  { name: "full", label: "Full", words: "No breaks, and as many tasks as fit." },
];

export interface PlanningPace {
  pace: PaceName;
  revision: number;
}

function normalizePace(value: unknown): PlanningPace | undefined {
  if (typeof value !== "object" || value === null) return undefined;
  const { pace, revision } = value as Record<string, unknown>;
  const known = paces.find((item) => item.name === pace);
  if (!known || typeof revision !== "number" || !Number.isSafeInteger(revision) || revision < 0) {
    return undefined;
  }
  return { pace: known.name, revision };
}

/** The pace in use, or nothing where there is no planner to pace. */
export async function loadPlanningPace(
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<PlanningPace | null> {
  const method = findWailsMethod(root, ["GetPlanningPace"]);
  return method ? (normalizePace(await method()) ?? null) : null;
}

/** Keeps the pace, and has every list of suggestions read the plan again. */
export async function savePlanningPace(
  pace: PaceName,
  baseRevision: number,
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<PlanningPace> {
  const method = findWailsMethod(root, ["SavePlanningPace"]);
  const saved = method ? normalizePace(await method({ pace, baseRevision })) : undefined;
  if (!saved) throw new Error("The pace could not be changed.");
  notifyCalendarDataChanged();
  return saved;
}
