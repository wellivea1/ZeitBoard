import { useState } from "react";
import type { LocalAgentStatus } from "../../data/localAgent";
import { ClaudePackagesRow } from "./ClaudePackagesRow";
import { SettingRow, SettingsGroup } from "./SettingRow";

function connection(status: LocalAgentStatus | null) {
  if (!status) return "Checking…";
  if (status.running && status.endpoint) return `Ready to connect at ${status.endpoint}`;
  return status.message || "Not running just now";
}

/** What an assistant connected here may do, and what it is never given. */
function WhatTheySee({ status }: { status: LocalAgentStatus | null }) {
  const can = [
    status?.localStoreAvailable === false
      ? "Read your day. Not just now: your records could not be opened."
      : "Read your day: when you are likely to be awake, and when you are busy.",
    status?.appearanceStatus === "error"
      ? "Change how ZeitBoard looks. Not just now."
      : "Change how ZeitBoard looks.",
    status?.backendProposalsAvailable
      ? "Suggest times for your tasks, which wait for your answer."
      : "Suggest times for your tasks, but only with your own server connected.",
  ];
  return (
    <div className="setting-more">
      <h3>They can</h3>
      <ul>
        {can.map((item) => (
          <li key={item}>{item}</li>
        ))}
      </ul>
      <h3>They are never given</h3>
      <ul>
        <li>Your sleep records, night by night.</li>
        <li>What your tasks are called, and your notes on them.</li>
        <li>
          The names and strengths of your medications, your notes, your clinician's instructions,
          and exactly when you took each dose.
        </li>
        <li>Your notes on disruptions, and exactly when you made them.</li>
      </ul>
    </div>
  );
}

export function LocalAgentSettings({
  status,
  error,
}: {
  status: LocalAgentStatus | null;
  error: string;
}) {
  const [open, setOpen] = useState(false);
  return (
    <SettingsGroup title="Other assistants">
      <SettingRow title="Claude, or another that uses MCP" about={connection(status)}>
        <span className="row-words">
          <button type="button" data-quiet aria-expanded={open} onClick={() => setOpen(!open)}>
            What they see
          </button>
        </span>
      </SettingRow>
      {open && <WhatTheySee status={status} />}
      <ClaudePackagesRow />
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </SettingsGroup>
  );
}
