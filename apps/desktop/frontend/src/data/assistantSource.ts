import { usesChatGPTPlan, type AssistantStatus } from "./assistant";

// Where the assistant's answers come from, in the words the panel uses.

// The services a server can be set to ask, by their own names. One of the
// owner's own choosing has no name to give.
const providerNames: Record<string, string> = {
  anthropic: "Anthropic",
  openai: "OpenAI",
  opencode_zen: "OpenCode Zen",
  openrouter: "OpenRouter",
};

export const providerName = (status: AssistantStatus | undefined) =>
  providerNames[status?.provider ?? ""] ?? "";

/** What a model still needs before it can answer, said as what to do; "" for nothing. */
export function assistantNeeds(status: AssistantStatus | undefined): string {
  if (!status?.enabled || status.configured) return "";
  if (!usesChatGPTPlan(status)) return "Set up an assistant";
  if (status.problem === "model_needed") return "Choose a model";
  return status.problem === "sign_in_ended" ? "Sign in to ChatGPT again" : "Sign in to ChatGPT";
}
