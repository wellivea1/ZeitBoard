import { useEffect, useRef, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";

// What is said about using a ChatGPT plan, wherever it is signed in to.

/** Says, once, that the plan now pays: OpenAI's own words, then ZeitBoard's. */
export function PlanWelcome({ onClose }: { onClose: () => void }) {
  const button = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const active = document.activeElement;
    const previous = active instanceof HTMLElement && active !== document.body ? active : null;
    button.current?.focus();
    // The button that began the sign-in is gone by now; the row it became takes
    // the focus instead.
    return () =>
      (previous?.isConnected
        ? previous
        : document.getElementById("assistant-plan-card-title")
      )?.focus();
  }, []);
  const onKey = (event: KeyboardEvent) => {
    if (event.key === "Escape") onClose();
    // The one control keeps the focus, as a modal dialog does.
    if (event.key === "Tab") event.preventDefault();
  };
  // Over the whole window, and outside the settings section's own styles.
  return createPortal(
    <div className="plan-welcome-backdrop">
      <div
        className="plan-welcome"
        role="dialog"
        aria-modal="true"
        aria-labelledby="plan-welcome-title"
        aria-describedby="plan-welcome-body"
        onKeyDown={onKey}
      >
        <h2 id="plan-welcome-title">You're using your ChatGPT plan.</h2>
        <p id="plan-welcome-body">
          The assistant's messages count against your plan's limits, which you can manage in
          ChatGPT's settings.
        </p>
        <button ref={button} className="button primary" type="button" onClick={onClose}>
          Got it
        </button>
      </div>
    </div>,
    document.body,
  );
}

/** What reaches OpenAI, said before the owner signs in. */
export function WhatIsSent() {
  return (
    <dl className="setting-more setting-disclosure">
      <dt>OpenAI is sent</dt>
      <dd>
        what you write, your last few messages, when you are likely to be awake or asleep, when you
        are busy, and how long each task takes. ZeitBoard asks it to keep none of this; OpenAI does
        not say whether it does.
      </dd>
      <dt>It is never sent</dt>
      <dd>
        the names of your tasks, events or medications, your notes, your sleep records, or a
        question ZeitBoard recognises as medical.
      </dd>
    </dl>
  );
}
