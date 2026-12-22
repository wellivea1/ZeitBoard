import type { LocalAgentStatus } from "../../data/localAgent";
import { ClaudePackagesCard } from "./ClaudePackagesCard";

interface LocalAgentSettingsProps {
  status: LocalAgentStatus | null;
  error: string;
}

function capabilityStatus(status: LocalAgentStatus | null, available: boolean) {
  if (!status) return "Checking";
  return available ? "Yes" : "Not just now";
}

function endpointStatus(status: LocalAgentStatus | null) {
  if (!status) return "Checking";
  return status.running ? "Ready" : "Not running";
}

export function LocalAgentSettings({ status, error }: LocalAgentSettingsProps) {
  return (
    <section className="settings-section local-agent-panel">
      <div className="data-control-intro">
        <h2>Other assistants</h2>
        <p className="settings-copy">
          Claude, or another assistant that uses MCP, can connect to ZeitBoard while it runs on this
          computer. No server is needed. If you speak to one, it does the listening: ZeitBoard never
          uses your microphone.
        </p>
      </div>

      <div className="data-control-grid">
        <section className="data-control-card" aria-labelledby="local-agent-status-title">
          <div>
            <h3 id="local-agent-status-title">The connection</h3>
            <p>
              Only programs on this computer can use it, and each needs a key that changes every
              time ZeitBoard starts.
            </p>
          </div>
          <dl className="sync-status-list">
            <div>
              <dt>Status</dt>
              <dd>{endpointStatus(status)}</dd>
            </div>
            <div>
              <dt>Address</dt>
              <dd>{!status ? "Checking" : status.endpoint || "None just now"}</dd>
            </div>
            <div>
              <dt>Can read your day</dt>
              <dd>{capabilityStatus(status, status?.localStoreAvailable ?? false)}</dd>
            </div>
            <div>
              <dt>Can change how ZeitBoard looks</dt>
              <dd>
                {!status
                  ? "Checking"
                  : status.appearanceStatus === "error"
                    ? "Not just now"
                    : "Yes"}
              </dd>
            </div>
            <div>
              <dt>Can suggest times for tasks</dt>
              <dd>
                {!status
                  ? "Checking"
                  : status.backendProposalsAvailable
                    ? "Yes, and you decide on each"
                    : "Only with your own server connected"}
              </dd>
            </div>
          </dl>
          {status?.message && (
            <p className="settings-copy" role="status">
              {status.message}
            </p>
          )}
        </section>

        <section className="data-control-card" aria-labelledby="local-agent-boundaries-title">
          <div>
            <h3 id="local-agent-boundaries-title">What they are never given</h3>
            <p>
              An assistant that runs in the cloud, as Claude does, handles what it reads there,
              under its own privacy terms.
            </p>
          </div>
          <ul className="settings-boundary-list">
            <li>Your sleep records, night by night.</li>
            <li>What your tasks are called, and your notes on them.</li>
            <li>
              The names and strengths of your medications, your notes, your clinician's
              instructions, and exactly when you took each dose.
            </li>
            <li>Your notes on disruptions, and exactly when you made them.</li>
          </ul>
          <p>
            They can only suggest: nothing changes until you accept it. ZeitBoard refuses medical
            questions from them, as it does from you.
          </p>
        </section>

        <ClaudePackagesCard />
      </div>

      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
