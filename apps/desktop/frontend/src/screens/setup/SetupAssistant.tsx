import { useState } from "react";
import { PlanWelcome, WhatIsSent } from "../../components/ChatGPTPlan";
import {
  cancelChatGPTSignIn,
  connectChatGPT,
  planWelcomed,
  rememberPlanWelcomed,
  reopenChatGPTSignIn,
} from "../../data/assistant";

/** Signing in to ChatGPT, after saying what it is sent. */
export function SetupAssistant({ onDone }: { onDone: () => void }) {
  const [waiting, setWaiting] = useState(false);
  const [welcome, setWelcome] = useState(false);
  const [error, setError] = useState("");

  const connect = () => {
    setWaiting(true);
    setError("");
    void connectChatGPT().then(
      (result) => {
        setWaiting(false);
        if (result.state !== "connected") {
          setError("Signing in did not finish.");
          return;
        }
        if (planWelcomed()) onDone();
        else setWelcome(true);
      },
      (reason: unknown) => {
        setWaiting(false);
        setError(reason instanceof Error ? reason.message : "Signing in did not finish.");
      },
    );
  };

  if (waiting) {
    return (
      <div className="connect-ask" role="status">
        <h3>Sign in to ChatGPT in your browser</h3>
        <p>ZeitBoard goes on by itself once you have. It waits ten minutes.</p>
        <span className="row-words">
          <button type="button" onClick={() => void reopenChatGPTSignIn().catch(() => undefined)}>
            Open the page again
          </button>
          <button
            type="button"
            data-quiet
            onClick={() => void cancelChatGPTSignIn().catch(() => undefined)}
          >
            Cancel
          </button>
        </span>
      </div>
    );
  }
  return (
    <div className="setup-assistant">
      <p>Ask it when to do something, or what a chart means.</p>
      <WhatIsSent />
      <div className="setup-actions">
        <button className="button primary" type="button" onClick={connect}>
          Continue with ChatGPT
        </button>
      </div>
      <small>Works with ChatGPT Go, Plus, Pro and Business.</small>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {welcome && (
        <PlanWelcome
          onClose={() => {
            rememberPlanWelcomed();
            setWelcome(false);
            onDone();
          }}
        />
      )}
    </div>
  );
}
