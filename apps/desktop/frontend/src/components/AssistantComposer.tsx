import { useEffect, useRef, type KeyboardEvent } from "react";
import { stopAssistantMessage, usesChatGPTPlan, type AssistantStatus } from "../data/assistant";
import { assistantNeeds, providerName } from "../data/assistantSource";
import { AssistantMenu } from "./AssistantMenu";
import { Icon } from "./Icon";

/**
 * The one box at the foot of the panel: where a message is written, what will
 * answer it, and the button that sends it or stops the answer.
 */
export function AssistantComposer({
  status,
  draft,
  busy,
  asked,
  onDraft,
  onSend,
  onHelp,
}: {
  status: AssistantStatus | undefined;
  draft: string;
  /** An answer is on its way. */
  busy: boolean;
  /** Something was asked already; an empty chat says itself what is needed. */
  asked: boolean;
  onDraft: (draft: string) => void;
  onSend: (message: string) => void;
  onHelp: () => void;
}) {
  const onKey = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      onSend(draft);
    }
  };
  const box = useRef<HTMLTextAreaElement>(null);
  const enabled = Boolean(status?.enabled);
  // The panel was opened to write in, unless the owner is writing elsewhere.
  useEffect(() => {
    const writing = document.activeElement?.matches("input, select, textarea");
    if (enabled && !writing) box.current?.focus({ preventScroll: true });
  }, [enabled]);
  const needs = assistantNeeds(status);
  return (
    <div className="assistant-composer">
      <textarea
        ref={box}
        value={draft}
        rows={1}
        maxLength={2000}
        placeholder="Ask about your sleep or your plans"
        disabled={!enabled}
        aria-label="Message the assistant"
        onChange={(event) => onDraft(event.target.value)}
        onKeyDown={onKey}
      />
      <div>
        {needs ? (
          asked && <a href="#/settings/assistant">{needs}</a>
        ) : usesChatGPTPlan(status) && status ? (
          <AssistantMenu status={status} busy={busy} onHelp={onHelp} />
        ) : (
          <span>{providerName(status)}</span>
        )}
        {busy ? (
          <button
            className="assistant-send"
            type="button"
            aria-label="Stop"
            title="Stop"
            onClick={() => void stopAssistantMessage()}
          >
            <Icon name="stop" />
          </button>
        ) : (
          <button
            className="assistant-send"
            type="button"
            aria-label="Send"
            title="Send"
            disabled={!enabled || !draft.trim()}
            onClick={() => onSend(draft)}
          >
            <Icon name="send" />
          </button>
        )}
      </div>
    </div>
  );
}
