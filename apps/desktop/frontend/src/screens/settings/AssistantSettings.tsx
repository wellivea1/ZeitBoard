import { useState, type ReactNode } from "react";
import {
  assistantConnectionChangedEvent,
  cancelChatGPTSignIn,
  chooseAssistantModel,
  connectChatGPT,
  disconnectChatGPT,
  figuresWanted,
  listAssistantModels,
  loadAssistantConnection,
  openAssistantPage,
  planWelcomed,
  rememberPlanWelcomed,
  wantFigures,
  type AssistantConnection,
  type AssistantModel,
} from "../../data/assistant";
import { AssistantAdvice } from "../../components/AssistantAdvice";
import { PlanWelcome, WhatIsSent } from "../../components/ChatGPTPlan";
import { levelName, reasoningOptions } from "../../data/assistantReasoning";
import { useLoaded } from "../../state/useLoaded";
import { SettingRow, SettingsGroup, SettingSwitch } from "./SettingRow";

// Settings › Assistant: the assistant on the owner's ChatGPT plan (ADR-0066).
// Signing in opens ChatGPT in the browser; these rows only ever learn where the
// sign-in stands.

const unreadable: AssistantConnection = {
  reachable: false,
  offered: false,
  message: "The assistant's sign-in could not be read just now.",
};

function failure(reason: unknown, fallback: string) {
  return reason instanceof Error ? reason.message : fallback;
}

function PlanRow({ about, children }: { about: string; children?: ReactNode }) {
  return (
    <SettingRow
      title={
        <span id="assistant-plan-card-title" tabIndex={-1}>
          Your ChatGPT plan
        </span>
      }
      about={about}
    >
      {children}
    </SettingRow>
  );
}

/** Where the sign-in stands, and what can be done about it. */
function Plan({
  connection,
  waiting,
  busy,
  onConnect,
  onDisconnect,
  onOpen,
}: {
  connection: AssistantConnection | null | undefined;
  /** The browser has the sign-in page open. */
  waiting: boolean;
  busy: boolean;
  onConnect: () => void;
  onDisconnect: () => void;
  onOpen: (page: "usage" | "help") => void;
}) {
  if (connection === undefined) return <PlanRow about="Checking…" />;
  if (connection === null) {
    return <PlanRow about="Signing in works in the ZeitBoard app, not in a preview" />;
  }
  if (!connection.reachable) {
    return <PlanRow about={connection.message ?? "The server could not be reached just now"} />;
  }
  if (!connection.offered) {
    // Said by the desktop for a server too old to offer a sign-in; otherwise
    // the server's configuration does not name ChatGPT (ADR-0066).
    return (
      <PlanRow
        about={
          connection.message ??
          "Your server does not offer signing in to ChatGPT. To offer it, set the assistant's provider to chatgpt in the server's configuration."
        }
      />
    );
  }
  const leave = (
    <button type="button" data-quiet disabled={busy || waiting} onClick={onDisconnect}>
      Disconnect
    </button>
  );
  if (connection.state === "connected") {
    return (
      <PlanRow about={`Signed in as ${connection.email ?? "your ChatGPT account"}`}>
        <button className="button secondary compact" type="button" onClick={() => onOpen("usage")}>
          Manage usage
        </button>
        <span className="row-words">{leave}</span>
      </PlanRow>
    );
  }
  const ended = connection.state === "sign_in_ended";
  return (
    <>
      <PlanRow
        about={
          ended
            ? `The sign-in to ${connection.email ?? "ChatGPT"} has ended. Sign in again to keep using the assistant.`
            : "Works with ChatGPT Go, Plus, Pro and Business. No API key is needed."
        }
      >
        <span className="row-words">
          {ended && !waiting && leave}
          <button type="button" data-quiet onClick={() => onOpen("help")}>
            Learn more
          </button>
        </span>
      </PlanRow>
      {connection.problem === "plan_not_shared" && (
        <p className="form-error">
          ChatGPT did not share your plan with ZeitBoard. When ChatGPT asks, allow ZeitBoard to use
          it.
        </p>
      )}
      <WhatIsSent />
      {waiting ? (
        <div className="setting-submit" role="status">
          <span>Finish signing in to ChatGPT in your browser. ZeitBoard waits ten minutes.</span>
          <button className="button ghost" type="button" onClick={() => void cancelChatGPTSignIn()}>
            Cancel
          </button>
        </div>
      ) : (
        <div className="setting-submit">
          <button className="button primary" type="button" disabled={busy} onClick={onConnect}>
            {ended ? "Sign in again" : "Continue with ChatGPT"}
          </button>
        </div>
      )}
    </>
  );
}

/** Which of the plan's models the assistant asks, and how hard it thinks. */
function ModelChoice({
  connection,
  models,
  busy,
  onChoose,
  onReason,
}: {
  connection: AssistantConnection;
  models: AssistantModel[] | null | undefined;
  busy: boolean;
  onChoose: (slug: string) => void;
  onReason: (level: string) => void;
}) {
  if (!models) {
    return (
      <SettingRow
        title="Model"
        about={
          models === undefined
            ? "Reading your plan's models…"
            : `${connection.model ? `${connection.model}. ` : ""}Your plan's models could not be read just now.`
        }
      />
    );
  }
  // A model the server's configuration chose may not be listed by name.
  const options =
    connection.model && !models.some((model) => model.slug === connection.model)
      ? [{ slug: connection.model, displayName: connection.model, reasoning: [] }, ...models]
      : models;
  const levels = options.find((model) => model.slug === connection.model)?.reasoning ?? [];
  const level = connection.reasoning ?? "";
  return (
    <>
      <SettingRow
        title="Model"
        field={(props) => (
          <>
            <AssistantAdvice model={connection.model} reasoning={connection.reasoning} />
            <select
              {...props}
              value={connection.model ?? ""}
              disabled={busy}
              onChange={(event) => onChoose(event.target.value)}
            >
              {!connection.model && <option value="">Choose a model</option>}
              {options.map((model) => (
                <option key={model.slug} value={model.slug}>
                  {model.displayName}
                </option>
              ))}
            </select>
          </>
        )}
      />
      {levels.length > 0 && (
        <SettingRow
          title="Reasoning"
          field={(props) => (
            <select
              {...props}
              value={level}
              disabled={busy}
              onChange={(event) => onReason(event.target.value)}
            >
              {reasoningOptions(levels, level).map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          )}
        />
      )}
    </>
  );
}

/** Whether an answer may come with something drawn under it. */
function FiguresChoice() {
  const [wanted, setWanted] = useState(figuresWanted);
  return (
    <SettingSwitch
      title="Answer with day strips, task lists and drawings too"
      checked={wanted}
      onChange={(on) => {
        setWanted(on);
        wantFigures(on);
      }}
    />
  );
}

export function AssistantSettings({ syncKey }: { syncKey: string }) {
  const {
    data: connection,
    set,
    reload,
  } = useLoaded<AssistantConnection | null>(() => loadAssistantConnection(), {
    // These rows keep what each change of their own returns. The event also
    // comes from the rail, when an answer says that the sign-in has ended.
    events: [assistantConnectionChangedEvent],
    key: syncKey,
    fallback: () => unreadable,
  });
  const connected = connection?.state === "connected";
  // Read only while connected. Not connected, the value is "not read", so a
  // new connection shows its models loading rather than an empty list.
  const models = useLoaded<AssistantModel[] | null | undefined>(
    () => (connected ? listAssistantModels() : Promise.resolve(undefined)),
    { key: connected ? `connected ${syncKey}` : "off", fallback: () => null },
  );
  const [waiting, setWaiting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [welcome, setWelcome] = useState(false);
  const locked = waiting || busy;

  const begin = () => {
    setError("");
    setMessage("");
  };

  const connect = () => {
    if (locked) return;
    begin();
    setWaiting(true);
    void connectChatGPT().then(
      (result) => {
        setWaiting(false);
        set(result);
        if (result.state !== "connected") {
          setError("Signing in did not finish.");
          return;
        }
        setMessage(`The assistant is signed in to ${result.email ?? "your ChatGPT account"}.`);
        if (!planWelcomed()) setWelcome(true);
      },
      (reason: unknown) => {
        setWaiting(false);
        setError(failure(reason, "Signing in did not finish."));
        reload();
      },
    );
  };

  const run = (
    operation: () => Promise<AssistantConnection>,
    done: (result: AssistantConnection) => string,
    fallback: string,
  ) => {
    if (locked) return;
    begin();
    setBusy(true);
    void operation().then(
      (result) => {
        setBusy(false);
        set(result);
        setMessage(done(result));
      },
      (reason: unknown) => {
        setBusy(false);
        setError(failure(reason, fallback));
        reload();
      },
    );
  };

  const choose = (slug: string) => {
    const name = models.data?.find((model) => model.slug === slug)?.displayName ?? slug;
    run(
      () => chooseAssistantModel(slug, connection?.reasoning ?? ""),
      () => `The assistant now asks ${name}.`,
      "The model could not be chosen.",
    );
  };

  const reason = (level: string) =>
    run(
      () => chooseAssistantModel(connection?.model ?? "", level),
      () =>
        level
          ? `The assistant now reasons at the level ${levelName(level)}.`
          : "ZeitBoard now picks the level.",
      "The level could not be changed.",
    );

  const disconnect = () =>
    run(
      disconnectChatGPT,
      (result) =>
        result.revoked === false
          ? "Disconnected. ChatGPT did not confirm it withdrew ZeitBoard's access, so remove ZeitBoard in ChatGPT's settings too."
          : "Disconnected.",
      "Disconnecting did not finish.",
    );

  const open = (page: "usage" | "help") =>
    void openAssistantPage(page).catch((reason: unknown) =>
      setError(failure(reason, "The page could not be opened.")),
    );

  return (
    <SettingsGroup title="Assistant">
      <Plan
        connection={connection}
        waiting={waiting}
        busy={busy}
        onConnect={connect}
        onDisconnect={disconnect}
        onOpen={open}
      />
      {connected && (
        <ModelChoice
          connection={connection}
          models={models.data}
          busy={locked}
          onChoose={choose}
          onReason={reason}
        />
      )}
      {connection?.reachable && <FiguresChoice />}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <p className="form-status" role="status" aria-live="polite">
        {/* "Signed in" is no longer so once the sign-in has ended. */}
        {connection?.state === "sign_in_ended" ? "" : message}
      </p>
      {welcome && (
        <PlanWelcome
          onClose={() => {
            rememberPlanWelcomed();
            setWelcome(false);
          }}
        />
      )}
    </SettingsGroup>
  );
}
