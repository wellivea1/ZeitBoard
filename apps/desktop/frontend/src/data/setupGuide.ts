import { findWailsMethod, type WailsRoot } from "./wailsBridge";

// After the first forecast: the optional steps that change what Home can say,
// and which are done. The desktop says which are done; the words and the links
// belong to the window.

export type SetupStepId = "phone" | "reaching" | "calendar" | "startup";

export interface SetupStep {
  id: SetupStepId;
  done: boolean;
}

export interface SetupStepWords {
  title: string;
  body: string;
  link: { href: string; label: string };
}

export const setupStepWords: Record<SetupStepId, SetupStepWords> = {
  phone: {
    title: "Nights from your phone",
    body: "The Android app can read them from your watch.",
    link: { href: "#/settings/sync", label: "Set up sync" },
  },
  reaching: {
    title: "Who you need to reach",
    body: "Home then shows when they are available while you are awake.",
    link: { href: "#/settings/reaching", label: "Set their hours" },
  },
  calendar: {
    title: "Your calendar",
    body: "Suggested times then keep clear of your events.",
    link: { href: "#/data-sources", label: "Add a calendar" },
  },
  startup: {
    title: "Start with Windows",
    body: "Reminders and sync then carry on with the window closed.",
    link: { href: "#/settings/computer", label: "Start at sign-in" },
  },
};

const STEP_IDS = Object.keys(setupStepWords) as SetupStepId[];

type UnknownRecord = Record<string, unknown>;

function isRecord(value: unknown): value is UnknownRecord {
  return typeof value === "object" && value !== null;
}

export function normalizeSetupGuide(value: unknown): SetupStep[] | undefined {
  if (!isRecord(value) || !Array.isArray(value.steps)) return undefined;
  const steps: SetupStep[] = [];
  for (const item of value.steps) {
    if (!isRecord(item)) return undefined;
    const id = STEP_IDS.find((candidate) => candidate === item.id);
    // A step this window has no words for is left out rather than shown blank.
    if (id && !steps.some((step) => step.id === id)) steps.push({ id, done: item.done === true });
  }
  return steps;
}

/** The steps, or none outside the desktop app or when they cannot be read. */
export async function loadSetupGuide(
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<SetupStep[]> {
  const method = findWailsMethod(root, ["GetSetupGuide"]);
  if (!method) return [];
  try {
    return normalizeSetupGuide(await method()) ?? [];
  } catch {
    return [];
  }
}
