import { useState } from "react";
import {
  assistantConnectionChangedEvent,
  chooseAssistantModel,
  listAssistantModels,
  type AssistantModel,
  type AssistantStatus,
} from "../data/assistant";
import { reasoningOptions } from "../data/assistantReasoning";
import { useLoaded } from "../state/useLoaded";

/** How hard the model thinks, chosen where the questions are asked. */
export function AssistantReasoning({
  status,
  disabled,
}: {
  status: AssistantStatus;
  disabled: boolean;
}) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const { data: models } = useLoaded<AssistantModel[] | null>(() => listAssistantModels(), {
    events: [assistantConnectionChangedEvent],
    fallback: () => null,
  });
  const model = models?.find((item) => item.slug === status.model);
  if (!status.model || !model || model.reasoning.length === 0) return null;
  const choose = (level: string) => {
    setSaving(true);
    setError("");
    chooseAssistantModel(model.slug, level)
      .catch(() => setError("The level could not be changed."))
      .finally(() => setSaving(false));
  };
  return (
    <p className="assistant-reasoning">
      <label>
        Reasoning
        <select
          value={status.reasoning ?? ""}
          disabled={disabled || saving}
          onChange={(event) => choose(event.target.value)}
        >
          {reasoningOptions(model.reasoning, status.reasoning ?? "").map((option) => (
            <option value={option.value} key={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      </label>
      {error && <span role="alert">{error}</span>}
    </p>
  );
}
