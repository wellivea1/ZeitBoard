import type { KeyboardEvent } from "react";
import {
  openAssistantPage,
  stopAssistantMessage,
  usesChatGPTPlan,
  type AssistantStatus,
} from "../data/assistant";
import { AssistantReasoning } from "./AssistantReasoning";

/**
 * The foot of the assistant's panel: where a message is written, sent and
 * stopped, and for a ChatGPT plan how hard it thinks and what it has used.
 */
export function AssistantComposer({
  status,
  draft,
  busy,
  onDraft,
  onSend,
}: {
  status: AssistantStatus | undefined;
  draft: string;
  /** An answer is on its way. */
  busy: boolean;
  onDraft: (draft: string) => void;
  onSend: (message: string) => void;
}) {
  const onKey = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      onSend(draft);
    }
  };
  return (
    <>
      <div className="assistant-composer">
        <textarea
          value={draft}
          rows={1}
          maxLength={2000}
          placeholder={status?.enabled ? "Message the assistant" : "The assistant is not available"}
          disabled={!status?.enabled}
          aria-label="Message the assistant"
          onChange={(event) => onDraft(event.target.value)}
          onKeyDown={onKey}
        />
        {busy ? (
          <button
            className="button secondary assistant-send"
            type="button"
            onClick={() => void stopAssistantMessage()}
          >
            Stop
          </button>
        ) : (
          <button
            className="button primary assistant-send"
            type="button"
            disabled={!status?.enabled || !draft.trim()}
            onClick={() => onSend(draft)}
          >
            Send
          </button>
        )}
      </div>
      {status?.configured && usesChatGPTPlan(status) && (
        <>
          <AssistantReasoning status={status} disabled={busy} />
          <p className="assistant-plan-line">
            Using your ChatGPT plan ·{" "}
            <button type="button" onClick={() => void openAssistantPage("usage")}>
              Manage usage
            </button>
          </p>
        </>
      )}
    </>
  );
}
