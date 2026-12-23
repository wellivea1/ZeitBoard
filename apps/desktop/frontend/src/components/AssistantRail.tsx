import { useEffect, useRef, useState } from "react";
import {
  assistantConnectionChangedEvent,
  loadAssistantStatus,
  sendAssistantMessage,
  usesChatGPTPlan,
  type AssistantExchange,
  type AssistantReply,
  type AssistantStatus,
} from "../data/assistant";
import type { BackendProposal } from "../data/backendProposals";
import { useBackendProposals } from "../state/backendProposals";
import { AdviceText, adviceTitle } from "./AssistantAdvice";
import { AssistantComposer } from "./AssistantComposer";
import { AssistantSuggestion } from "./AssistantSuggestion";
import { AssistantTranscript, type ChatMessage } from "./AssistantTranscript";
import { Icon } from "./Icon";

// The assistant's panel (ADR-0085): its name, the conversation, and one box to
// write in. What answers, and what it costs, wait in the box's menu; what is
// waiting to be decided is in Plan, and beside the answer that suggested it.
// Nothing here applies a schedule change directly.

/** How much of the conversation goes with a new message, and for how long. */
const rememberedExchanges = 3;
const rememberedForMs = 60 * 60 * 1000;

/**
 * The last few exchanges the model had, so that "the longer one" and "what
 * about Friday instead?" make sense. Refusals, failures and what this computer
 * answered itself were never the model's, and stay out.
 */
function rememberedFrom(messages: ChatMessage[], now: number): AssistantExchange[] {
  const exchanges: AssistantExchange[] = [];
  messages.forEach((message, index) => {
    const asked = messages[index - 1];
    if (!message.modelSaidAt || now - message.modelSaidAt > rememberedForMs) return;
    if (asked?.role !== "user") return;
    const proposalId = message.proposals?.[0]?.proposalId;
    exchanges.push({
      asked: asked.text,
      answered: message.said ?? message.text,
      ...(proposalId ? { proposalId } : {}),
      ...(message.shown ? { shown: message.shown } : {}),
    });
  });
  return exchanges.slice(-rememberedExchanges);
}

/** What testing found of the models and levels, in place of the chat until it is closed. */
function Advice({ status, onClose }: { status: AssistantStatus | undefined; onClose: () => void }) {
  const back = useRef<HTMLButtonElement>(null);
  useEffect(() => back.current?.focus(), []);
  return (
    <section
      className="assistant-help"
      aria-label={adviceTitle}
      onKeyDown={(event) => event.key === "Escape" && onClose()}
    >
      <button type="button" ref={back} onClick={onClose}>
        Back to the chat
      </button>
      <AdviceText model={status?.model} reasoning={status?.reasoning} />
    </section>
  );
}

export function AssistantRail({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [status, setStatus] = useState<AssistantStatus>();
  const [helping, setHelping] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const {
    data: queue,
    busyProposalId,
    refresh: refreshProposals,
    ingest: ingestProposals,
    decide: decideProposal,
  } = useBackendProposals();
  const nextId = useRef(1);

  useEffect(() => {
    if (!open) return;
    let current = true;
    const readStatus = () =>
      void loadAssistantStatus().then((loaded) => {
        if (current) setStatus(loaded);
      });
    readStatus();
    refreshProposals();
    // Signing in or out in Settings while the rail is open shows here.
    window.addEventListener(assistantConnectionChangedEvent, readStatus);
    return () => {
      current = false;
      window.removeEventListener(assistantConnectionChangedEvent, readStatus);
    };
  }, [open, refreshProposals]);

  const appendMessage = (message: Omit<ChatMessage, "id">) => {
    setMessages((existing) => [...existing, { ...message, id: nextId.current++ }]);
  };

  const applyReply = (reply: AssistantReply) => {
    ingestProposals(reply.proposals);
    appendMessage({
      role: "assistant",
      text: reply.answer,
      refusal: reply.result === "refused_medical",
      ...(reply.names ? { names: reply.names } : {}),
      ...(reply.figures ? { figures: reply.figures } : {}),
      ...(reply.said ? { said: reply.said } : {}),
      ...(reply.shown ? { shown: reply.shown } : {}),
      ...(reply.reason ? { reason: reply.reason } : {}),
      ...(reply.proposals.length > 0 ? { proposals: reply.proposals } : {}),
      ...(reply.available &&
      !reply.local &&
      !reply.reason &&
      reply.result !== "refused_medical" &&
      reply.result !== "stopped"
        ? { modelSaidAt: Date.now() }
        : {}),
    });
    // An answer from this computer's records says nothing of the server's, and
    // one that was stopped says nothing at all.
    if (reply.available && !reply.local && reply.result !== "stopped") {
      // A reply does not say what a sign-in still needs; that is kept until
      // the status is read again.
      setStatus((previous) => ({
        enabled: true,
        configured: reply.configured,
        ...(reply.provider ? { provider: reply.provider } : {}),
        ...(reply.model ? { model: reply.model } : {}),
        ...(reply.reasoning ? { reasoning: reply.reasoning } : {}),
        ...(reply.auth ? { auth: reply.auth } : {}),
        ...(!reply.configured && previous?.problem ? { problem: previous.problem } : {}),
      }));
    }
    // A sign-in that ended or a model gone changes what the header says, and
    // what the settings card offers when it is open beside this.
    if (reply.reason) window.dispatchEvent(new Event(assistantConnectionChangedEvent));
  };

  const send = (text: string) => {
    const message = text.trim();
    if (!message || busy) return;
    appendMessage({ role: "user", text: message });
    setDraft("");
    setBusy(true);
    sendAssistantMessage(message, rememberedFrom(messages, Date.now()))
      .then(applyReply)
      .catch((error: unknown) => {
        appendMessage({
          role: "assistant",
          text:
            error instanceof Error ? error.message : "Something went wrong. Nothing was changed.",
        });
      })
      .finally(() => setBusy(false));
  };

  // A decision that did not go as asked says why on its card: a time that no
  // longer fits is not approved, and one approved but not written says so.
  const [decisionNotes, setDecisionNotes] = useState<Record<string, string>>({});
  const onDecide = (proposal: BackendProposal, decision: "approved" | "rejected") => {
    if (!proposal.decisionToken) return;
    const noteFor = (note: string) =>
      setDecisionNotes((notes) => ({ ...notes, [proposal.proposalId]: note }));
    noteFor("");
    void decideProposal(proposal, decision).then(
      (result) =>
        noteFor(result.decisionNote ?? (result.status === "error" ? (result.message ?? "") : "")),
      () => noteFor("Your answer could not be saved. Try again."),
    );
  };

  const currentProposal = new Map(
    queue.proposals.map((proposal) => [proposal.proposalId, proposal]),
  );

  if (!open) return null;

  return (
    <aside className="assistant-rail" aria-label="Assistant">
      <header className="assistant-header">
        <h2>Assistant</h2>
        <button
          className="icon-button"
          type="button"
          aria-label="Close assistant"
          onClick={onClose}
        >
          <Icon name="close" />
        </button>
      </header>
      {helping ? (
        <Advice status={status} onClose={() => setHelping(false)} />
      ) : (
        <AssistantTranscript
          status={status}
          messages={messages}
          busy={busy}
          plan={usesChatGPTPlan(status)}
          onExample={send}
          suggestion={(proposal) => (
            <AssistantSuggestion
              proposal={currentProposal.get(proposal.proposalId) ?? proposal}
              busy={busy || busyProposalId !== null}
              note={decisionNotes[proposal.proposalId]}
              onDecide={onDecide}
              key={proposal.proposalId}
            />
          )}
        />
      )}
      {/* Without a server there is nothing to write to, and the chat says so. */}
      {!helping && status?.enabled !== false && (
        <AssistantComposer
          status={status}
          draft={draft}
          busy={busy}
          asked={messages.length > 0}
          onDraft={setDraft}
          onSend={send}
          onHelp={() => setHelping(true)}
        />
      )}
    </aside>
  );
}
