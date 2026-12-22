import type {
  BackendSyncInput,
  BackendSyncStatus,
  ServerCertificate,
} from "../../data/backendSync";
import { momentInSentence } from "../../utils/relativeTime";
import { appLocale } from "../../utils/appLocale";

interface BackendSyncSettingsProps {
  status: BackendSyncStatus;
  form: BackendSyncInput;
  /** The certificate trusted for the server, chosen or kept; none when absent. */
  certificate?: ServerCertificate;
  busy: boolean;
  error: string;
  message: string;
  onFormChange: (changes: Partial<BackendSyncInput>) => void;
  onChooseCertificate: () => void;
  onRemoveCertificate: () => void;
  onConfigure: () => void;
  onDisable: () => void;
  onSyncNow: () => void;
}

function fingerprintLines(fingerprint: string) {
  const bytes = fingerprint.split(":");
  return [bytes.slice(0, 16).join(":"), bytes.slice(16).join(":")].filter(Boolean);
}

// A server with its own certificate or authority is trusted by that
// certificate, with verification on (ADR-0055). The fingerprint is shown in
// full: it is how the owner checks it against what the server prints.
function CertificateRow({
  certificate,
  busy,
  onChoose,
  onRemove,
}: {
  certificate?: ServerCertificate;
  busy: boolean;
  onChoose: () => void;
  onRemove: () => void;
}) {
  const until = certificate
    ? new Date(certificate.expiresAt).toLocaleDateString(appLocale, {
        month: "short",
        day: "numeric",
        year: "numeric",
      })
    : "";
  return (
    <div className="backend-sync-certificate">
      <span>
        <strong>Server certificate</strong>
        {certificate ? (
          <>
            <small>
              {certificate.subject || "Unnamed"}, until {until}
            </small>
            {/* Two lines of sixteen bytes, so a line never breaks inside one. */}
            <code aria-label={`SHA-256 fingerprint ${certificate.fingerprint}`}>
              {fingerprintLines(certificate.fingerprint).map((line) => (
                <span key={line}>{line}</span>
              ))}
            </code>
          </>
        ) : (
          <small>Needed only if your server made its own certificate.</small>
        )}
      </span>
      {certificate ? (
        <button className="button ghost compact" type="button" disabled={busy} onClick={onRemove}>
          Remove
        </button>
      ) : (
        <button
          className="button secondary compact"
          type="button"
          disabled={busy}
          onClick={onChoose}
        >
          Choose certificate
        </button>
      )}
    </div>
  );
}

// The value beside "Last sync": "Today at 2:51 PM", or "Not yet".
function lastSyncWording(lastSyncAt: string | undefined) {
  if (!lastSyncAt) return "Not yet";
  const moment = momentInSentence(new Date(lastSyncAt), new Date());
  return moment.charAt(0).toUpperCase() + moment.slice(1);
}

function statusLabel(status: BackendSyncStatus) {
  if (!status.enabled) return "Off";
  if (status.status === "error") return "Needs attention";
  return "Connected";
}

export function BackendSyncSettings({
  status,
  form,
  certificate,
  busy,
  error,
  message,
  onFormChange,
  onChooseCertificate,
  onRemoveCertificate,
  onConfigure,
  onDisable,
  onSyncNow,
}: BackendSyncSettingsProps) {
  return (
    <section className="settings-section backend-sync-panel">
      <div className="data-control-intro">
        <h2>Your server</h2>
        <p className="settings-copy">
          Off unless you connect one. Then your sleep, tasks and accepted times, medications and
          doses, events and disruptions go to your own server, so your phone and other computers
          have them too. Deleting something deletes it everywhere. What this computer records of its
          own use stays here.
        </p>
        {/* The detail matters for trust, but not on every visit. */}
        <details className="settings-more fold">
          <summary>How syncing works</summary>
          <p className="settings-copy">
            ZeitBoard syncs when it starts and about once a minute while it runs, also with its
            window hidden. If a sync is interrupted, the next one carries on from there. Quitting
            ZeitBoard stops it.
          </p>
          <p className="settings-copy">
            If connecting fails, the earlier connection stays. What you deleted does not come back,
            even if the server is set back to an earlier state. Connecting to a different server
            sends it what is on this computer, and leaves the old server's copy where it is.
          </p>
        </details>
      </div>
      <div className="data-control-grid">
        <section
          className="data-control-card backend-sync-card"
          aria-labelledby="backend-sync-connect-title"
        >
          <div>
            <h3 id="backend-sync-connect-title">Connect to it</h3>
            <p>The address and the enrollment secret come from setting up your server.</p>
          </div>
          <form
            className="backend-sync-form"
            onSubmit={(event) => {
              event.preventDefault();
              onConfigure();
            }}
          >
            <label htmlFor="backend-sync-url">
              Server address
              <input
                id="backend-sync-url"
                type="url"
                placeholder="https://zeitboard.example.com"
                value={form.backendUrl}
                disabled={busy}
                onChange={(event) => onFormChange({ backendUrl: event.target.value })}
              />
            </label>
            <label htmlFor="backend-sync-secret">
              Enrollment secret
              <input
                id="backend-sync-secret"
                type="password"
                value={form.enrollmentSecret}
                disabled={busy}
                onChange={(event) => onFormChange({ enrollmentSecret: event.target.value })}
              />
            </label>
            <label htmlFor="backend-sync-label">
              A name for this computer
              <input
                id="backend-sync-label"
                type="text"
                value={form.deviceLabel}
                disabled={busy}
                onChange={(event) => onFormChange({ deviceLabel: event.target.value })}
              />
            </label>
            <CertificateRow
              certificate={certificate}
              busy={busy}
              onChoose={onChooseCertificate}
              onRemove={onRemoveCertificate}
            />
            <label className="toggle-row backend-sync-dev-toggle" htmlFor="backend-sync-insecure">
              <span>
                <strong>Do not check the certificate</strong>
                <small>Only for a server on this same computer, while developing.</small>
              </span>
              <input
                id="backend-sync-insecure"
                type="checkbox"
                checked={form.insecureSkipVerify}
                disabled={busy}
                onChange={(event) => onFormChange({ insecureSkipVerify: event.target.checked })}
              />
            </label>
            <div className="backend-sync-actions">
              <button className="button primary" type="submit" disabled={busy || !form.backendUrl}>
                Connect
              </button>
              <button
                className="button secondary"
                type="button"
                onClick={onDisable}
                disabled={busy || !status.enabled}
              >
                Turn off sync
              </button>
            </div>
          </form>
        </section>
        <section
          className="data-control-card backend-sync-card"
          aria-labelledby="backend-sync-status-title"
        >
          <div>
            <h3 id="backend-sync-status-title">How it is going</h3>
          </div>
          <dl className="sync-status-list">
            <div>
              <dt>Status</dt>
              <dd>{statusLabel(status)}</dd>
            </div>
            <div>
              <dt>Server</dt>
              <dd>{status.backendUrl || "None yet"}</dd>
            </div>

            <div>
              <dt>Waiting to be sent</dt>
              <dd>{status.pendingPushCount}</dd>
            </div>
            {status.pendingErasureCount > 0 && (
              <div>
                <dt>Deletions waiting to be sent</dt>
                <dd>{status.pendingErasureCount}</dd>
              </div>
            )}
            {status.waitingRecordCount > 0 && (
              <div>
                <dt>Received, and waiting for the rest</dt>
                <dd>{status.waitingRecordCount}</dd>
              </div>
            )}
            {status.taskConflictCount > 0 && (
              <div>
                <dt>Tasks with two versions</dt>
                <dd>
                  {status.taskConflictCount} · <a href="#/plan/tasks">Choose one in Plan</a>
                </dd>
              </div>
            )}
            <div>
              <dt>Last sync</dt>
              <dd>{lastSyncWording(status.lastSyncAt)}</dd>
            </div>
          </dl>
          <button
            className="button secondary"
            type="button"
            onClick={onSyncNow}
            disabled={busy || !status.enabled}
          >
            Sync now
          </button>
          {status.lastError && <p className="form-error">{status.lastError}</p>}
        </section>
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <p className="form-status" role="status" aria-live="polite">
        {message}
      </p>
    </section>
  );
}
