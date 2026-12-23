import { useState } from "react";
import type {
  BackendSyncInput,
  BackendSyncStatus,
  ServerCertificate,
} from "../../data/backendSync";
import { momentInSentence } from "../../utils/relativeTime";
import { appLocale } from "../../utils/appLocale";
import { SettingRow, SettingsGroup, SettingSwitch } from "./SettingRow";

interface BackendSyncSettingsProps {
  /** Whether the status has been read. Before that, no server is not said to be off. */
  read: boolean;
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
  if (!certificate) {
    return (
      <SettingRow title="Server certificate" about="Only if your server made its own">
        <button
          className="button secondary compact"
          type="button"
          disabled={busy}
          onClick={onChoose}
        >
          Choose certificate
        </button>
      </SettingRow>
    );
  }
  const until = new Date(certificate.expiresAt).toLocaleDateString(appLocale, {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
  return (
    <SettingRow
      title="Server certificate"
      about={
        <>
          {certificate.subject || "Unnamed"}, until {until}
          {/* Two lines of sixteen bytes, so a line never breaks inside one. */}
          <code aria-label={`SHA-256 fingerprint ${certificate.fingerprint}`}>
            {fingerprintLines(certificate.fingerprint).map((line) => (
              <span key={line}>{line}</span>
            ))}
          </code>
        </>
      }
    >
      <span className="row-words">
        <button type="button" data-quiet disabled={busy} onClick={onRemove}>
          Remove
        </button>
      </span>
    </SettingRow>
  );
}

/** How the sync stands: "Last synced today at 2:51 PM. 3 records wait to be sent." */
function syncWords(status: BackendSyncStatus) {
  const count = (value: number, one: string, many: string) =>
    `${value} ${value === 1 ? one : many}`;
  return [
    status.lastSyncAt
      ? `Last synced ${momentInSentence(new Date(status.lastSyncAt), new Date())}`
      : "Not synced yet",
    status.pendingPushCount > 0 &&
      `${count(status.pendingPushCount, "record waits", "records wait")} to be sent`,
    status.pendingErasureCount > 0 &&
      `${count(status.pendingErasureCount, "deletion waits", "deletions wait")} to be sent`,
    status.waitingRecordCount > 0 &&
      `${count(status.waitingRecordCount, "record has", "records have")} come in and wait for the rest`,
  ]
    .filter(Boolean)
    .join(". ");
}

function ServerForm({
  status,
  form,
  certificate,
  busy,
  onFormChange,
  onChooseCertificate,
  onRemoveCertificate,
  onConfigure,
  onClose,
}: Omit<BackendSyncSettingsProps, "read" | "error" | "message" | "onDisable" | "onSyncNow"> & {
  onClose?: () => void;
}) {
  return (
    <form
      aria-label="Your server"
      onSubmit={(event) => {
        event.preventDefault();
        onConfigure();
      }}
    >
      <SettingRow
        title="Server address"
        field={(props) => (
          <input
            {...props}
            type="url"
            placeholder="https://zeitboard.example.com"
            value={form.backendUrl}
            disabled={busy}
            onChange={(event) => onFormChange({ backendUrl: event.target.value })}
          />
        )}
      />
      <SettingRow
        title="Enrollment secret"
        about="From setting up your server"
        field={(props) => (
          <input
            {...props}
            type="password"
            value={form.enrollmentSecret}
            disabled={busy}
            onChange={(event) => onFormChange({ enrollmentSecret: event.target.value })}
          />
        )}
      />
      <SettingRow
        title="A name for this computer"
        field={(props) => (
          <input
            {...props}
            type="text"
            value={form.deviceLabel}
            disabled={busy}
            onChange={(event) => onFormChange({ deviceLabel: event.target.value })}
          />
        )}
      />
      <CertificateRow
        certificate={certificate}
        busy={busy}
        onChoose={onChooseCertificate}
        onRemove={onRemoveCertificate}
      />
      <SettingSwitch
        title="Do not check the certificate"
        about="Only for a server on this same computer"
        checked={form.insecureSkipVerify}
        disabled={busy}
        onChange={(insecureSkipVerify) => onFormChange({ insecureSkipVerify })}
      />
      <div className="setting-submit">
        {status.enabled && form.backendUrl !== status.backendUrl && (
          <small>The new server is sent everything here. The old one keeps its copy.</small>
        )}
        <button className="button primary" type="submit" disabled={busy || !form.backendUrl}>
          Connect
        </button>
        {onClose && (
          <button className="button ghost" type="button" disabled={busy} onClick={onClose}>
            Cancel
          </button>
        )}
      </div>
    </form>
  );
}

export function BackendSyncSettings({
  read,
  error,
  message,
  onDisable,
  onSyncNow,
  ...form
}: BackendSyncSettingsProps) {
  const { status, busy } = form;
  const [changing, setChanging] = useState(false);
  if (!read) {
    return (
      <SettingsGroup title="Your server">
        <SettingRow title="Checking…" />
      </SettingsGroup>
    );
  }
  return (
    <SettingsGroup title="Your server">
      {status.enabled ? (
        <SettingRow
          title={status.status === "error" ? "Needs attention" : "Connected"}
          about={`${status.backendUrl}. ${syncWords(status)}`}
        >
          <button
            className="button secondary compact"
            type="button"
            disabled={busy}
            onClick={onSyncNow}
          >
            Sync now
          </button>
          <span className="row-words">
            <button
              type="button"
              data-quiet
              aria-expanded={changing}
              disabled={busy}
              onClick={() => setChanging(!changing)}
            >
              Change
            </button>
            <button type="button" data-quiet disabled={busy} onClick={onDisable}>
              Turn off sync
            </button>
          </span>
        </SettingRow>
      ) : (
        <SettingRow
          title="Not connected"
          about="It gives your phone and other computers everything you record here except desktop activity."
        />
      )}
      {status.taskConflictCount > 0 && (
        <SettingRow
          title={`${status.taskConflictCount} ${status.taskConflictCount === 1 ? "task has" : "tasks have"} two versions`}
        >
          <span className="row-words">
            <a href="#/plan/tasks">Choose one in Plan</a>
          </span>
        </SettingRow>
      )}
      {status.lastError && <p className="form-error">{status.lastError}</p>}
      {(!status.enabled || changing) && (
        <ServerForm {...form} onClose={status.enabled ? () => setChanging(false) : undefined} />
      )}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <p className="form-status" role="status" aria-live="polite">
        {message}
      </p>
    </SettingsGroup>
  );
}
