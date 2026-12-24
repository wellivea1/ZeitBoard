import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { openAssistantPage, type AssistantReason, type AssistantStatus } from "../data/assistant";
import type { AssistantFigure } from "../data/assistantFigures";
import { assistantNeeds } from "../data/assistantSource";
import type { BackendProposal } from "../data/backendProposals";
import { AssistantAnswer } from "./AssistantAnswer";

// The conversation in the assistant's panel, set as an interview is: a question
// in italics, its answer under it, and a rule before the next.

export interface ChatMessage {
  id: number;
  role: "user" | "assistant";
  text: string;
  /** What the ids in an answer are called, and what is drawn under it. */
  names?: Record<string, string>;
  figures?: AssistantFigure[];
  /** The answer and its figures as the model may be reminded of them. */
  said?: string;
  shown?: string;
  refusal?: boolean;
  /** Why the assistant could not answer, when the owner can act on it. */
  reason?: AssistantReason;
  proposals?: BackendProposal[];
  /** When it was said, for an answer the model gave and may be reminded of. */
  modelSaidAt?: number;
}

const examplePrompts = [
  "When is my next free stretch?",
  "Which days this week am I awake in office hours?",
  "When am I likely to fall asleep tonight?",
];

/**
 * What the owner can do about a reply that says why the assistant could not
 * answer. The answer itself already says what happened.
 */
function ReasonAction({ reason, plan }: { reason: AssistantReason | undefined; plan: boolean }) {
  const action = reasonAction(reason, plan);
  return action ? <div className="assistant-reason-actions">{action}</div> : null;
}

function reasonAction(reason: AssistantReason | undefined, plan: boolean): ReactNode {
  switch (reason) {
    case "usage_limit":
      // A key's limit is the operator's to raise; only the plan's has a page.
      return plan ? (
        <button
          className="button primary compact"
          type="button"
          onClick={() => void openAssistantPage("usage")}
        >
          Manage usage
        </button>
      ) : null;
    case "sign_in_needed":
    case "sign_in_ended":
    case "plan_not_shared":
      return (
        <a className="button secondary compact" href="#/settings/assistant">
          Sign in under Settings
        </a>
      );
    case "model_needed":
    case "model_unavailable":
      return (
        <a className="button secondary compact" href="#/settings/assistant">
          Choose a model
        </a>
      );
    case "not_eligible":
      return (
        <button
          className="button ghost compact"
          type="button"
          onClick={() => void openAssistantPage("help")}
        >
          Learn more
        </button>
      );
    default:
      return null;
  }
}

/** Said once an answer takes long enough to wonder about. */
const longThoughtMs = 8000;

function Thinking() {
  const [long, setLong] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setLong(true), longThoughtMs);
    return () => window.clearTimeout(timer);
  }, []);
  return (
    <div className="assistant-typing" aria-label="The assistant is thinking">
      <i />
      <i />
      <i />
      {long && <span>Still thinking</span>}
    </div>
  );
}

const settingsPages: [name: string, href: string][] = [
  ["Settings › Assistant", "#/settings/assistant"],
  ["Settings › Devices", "#/settings/devices"],
];

/** A sentence that sends the owner to a page of Settings, with that as the link. */
function SettingsSentence({ text }: { text: string }) {
  const page = settingsPages.find(([name]) => text.includes(name));
  if (!page) return text;
  const [before, after] = text.split(page[0]);
  return (
    <>
      {before}
      <a href={page[1]}>{page[0]}</a>
      {after}
    </>
  );
}

/** The chat before its first message: questions to begin with, or what it needs. */
function ChatEmpty({
  status,
  onExample,
}: {
  status: AssistantStatus | undefined;
  onExample: (prompt: string) => void;
}) {
  if (!status) return null;
  const needs = assistantNeeds(status);
  if (needs) {
    return (
      <p className="assistant-empty">
        <a href="#/settings/assistant">{needs}</a>
      </p>
    );
  }
  if (!status.enabled) {
    return (
      <p className="assistant-empty">
        <SettingsSentence text={status.message ?? "Sign in under Settings › Assistant."} />
      </p>
    );
  }
  return (
    <ul className="assistant-empty">
      {examplePrompts.map((prompt) => (
        <li key={prompt}>
          <button type="button" onClick={() => onExample(prompt)}>
            {prompt}
          </button>
        </li>
      ))}
    </ul>
  );
}

/** One question with what came of it. */
interface Exchange {
  id: number;
  messages: ChatMessage[];
}

function exchangesOf(messages: ChatMessage[]): Exchange[] {
  const exchanges: Exchange[] = [];
  for (const message of messages) {
    const last = exchanges.at(-1);
    if (last && message.role === "assistant") last.messages.push(message);
    else exchanges.push({ id: message.id, messages: [message] });
  }
  return exchanges;
}

export function AssistantTranscript({
  status,
  messages,
  busy,
  plan,
  onExample,
  suggestion,
}: {
  status: AssistantStatus | undefined;
  messages: ChatMessage[];
  /** An answer is on its way. */
  busy: boolean;
  /** The owner's ChatGPT plan pays for the answers. */
  plan: boolean;
  onExample: (prompt: string) => void;
  /** A time suggested with an answer, with the decision it waits for. */
  suggestion: (proposal: BackendProposal) => ReactNode;
}) {
  const transcript = useRef<HTMLDivElement>(null);
  useEffect(() => {
    // An answer is read from its beginning, so its question goes to the top. The
    // last exchange is as tall as the panel, so there is always room to do that.
    const last = transcript.current?.querySelector<HTMLElement>(".assistant-exchange:last-child");
    if (transcript.current && last) transcript.current.scrollTop = last.offsetTop;
  }, [messages, busy]);

  const exchanges = exchangesOf(messages);
  return (
    <div className="assistant-transcript" ref={transcript} aria-live="polite">
      {exchanges.length === 0 && <ChatEmpty status={status} onExample={onExample} />}
      {exchanges.map((exchange, index) => (
        <section className="assistant-exchange" key={exchange.id}>
          {exchange.messages.map((message) =>
            message.role === "user" ? (
              <p className="assistant-question" key={message.id}>
                {message.text}
              </p>
            ) : (
              <Fragment key={message.id}>
                <div
                  className="assistant-bubble"
                  data-refusal={message.refusal || undefined}
                  data-reason={message.reason}
                >
                  <AssistantAnswer
                    text={message.text}
                    names={message.names}
                    figures={message.figures}
                  />
                </div>
                <ReasonAction reason={message.reason} plan={plan} />
                {message.proposals?.map(suggestion)}
              </Fragment>
            ),
          )}
          {busy && index === exchanges.length - 1 && <Thinking />}
        </section>
      ))}
    </div>
  );
}
