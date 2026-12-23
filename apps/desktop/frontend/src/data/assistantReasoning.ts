// How hard the assistant's model thinks before it answers (ADR-0083). The names
// are OpenAI's own, so that they mean here what they mean in ChatGPT.

const levelNames: Record<string, string> = {
  none: "None",
  minimal: "Minimal",
  low: "Low",
  medium: "Medium",
  high: "High",
  xhigh: "Extra high",
  max: "Max",
};

export const levelName = (level: string) => levelNames[level] ?? level;

/** What the level is when the owner leaves it to ZeitBoard. */
export const automaticLevel = "low";

export interface ReasoningOption {
  /** "" leaves the level to ZeitBoard. */
  value: string;
  label: string;
}

/** The levels to choose from: ZeitBoard's own pick first, then the model's. */
export function reasoningOptions(levels: readonly string[], chosen: string): ReasoningOption[] {
  // One chosen before the model lost it stays in the list until another is.
  const listed = chosen && !levels.includes(chosen) ? [...levels, chosen] : levels;
  return [
    { value: "", label: `Automatic (${levelName(automaticLevel)})` },
    ...listed.map((level) => ({ value: level, label: levelName(level) })),
  ];
}
