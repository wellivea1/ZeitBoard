import { useState } from "react";
import { ConfirmDelete } from "../../components/ConfirmDelete";
import {
  deleteConfirmationToken,
  saveSleepDataExport,
  type SleepDataExportSummary,
} from "../../data/sleepDataControl";
import { notifySleepDataChanged } from "../../data/sleepDataEvents";
import { deleteAllSleepData } from "../../data/sleepEntries";
import { SettingRow, SettingsGroup } from "./SettingRow";
import { StorageProtectionPanel } from "./StorageProtectionPanel";

const counted = (count: number, noun: string) => `${count} ${noun}${count === 1 ? "" : "s"}`;

export function SleepDataSettings() {
  const [exported, setExported] = useState<SleepDataExportSummary | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const run = async (action: () => Promise<string>, failed: string) => {
    setBusy(true);
    setError("");
    setMessage("");
    try {
      setMessage(await action());
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : failed);
    } finally {
      setBusy(false);
    }
  };
  const save = () =>
    void run(async () => {
      const result = await saveSleepDataExport();
      if (result.canceled) return "Nothing was exported.";
      setExported(result);
      return result.saved ? `Saved to ${result.fileName}.` : "Your sleep data is ready.";
    }, "Your sleep could not be exported. Try again.");
  const erase = () =>
    void run(async () => {
      await deleteAllSleepData(deleteConfirmationToken);
      notifySleepDataChanged();
      setExported(null);
      setDeleting(false);
      return "All the sleep on this computer is deleted.";
    }, "Your sleep could not be deleted. Try again.");

  return (
    <>
      <SettingsGroup title="Your sleep data">
        <SettingRow title="Export sleep data" about="Every night and correction, as a JSON file">
          <button
            className="button secondary compact"
            type="button"
            aria-label="Export sleep data"
            onClick={save}
            disabled={busy}
          >
            Export
          </button>
        </SettingRow>
        {exported && (
          <details className="setting-more fold">
            <summary>
              {exported.fileName}, {counted(exported.observationCount, "sleep")} and{" "}
              {counted(exported.correctionCount, "correction")}, {exported.generatedLabel}
            </summary>
            <pre className="export-preview" aria-label="The start of the file">
              {exported.preview}
            </pre>
            {exported.previewTruncated && <small>Only the start is shown.</small>}
          </details>
        )}
        <SettingRow
          title="Delete all sleep data"
          about="Every night, nap and correction, here, on your server and on your other devices"
        >
          <span className="row-words">
            <button
              type="button"
              data-quiet
              aria-label="Delete all sleep data"
              disabled={busy}
              onClick={() => setDeleting(true)}
            >
              Delete
            </button>
          </span>
        </SettingRow>
        {deleting && (
          <ConfirmDelete
            question="Delete all your sleep data for good?"
            action="Delete it all"
            busy={busy}
            onConfirm={erase}
            onCancel={() => setDeleting(false)}
          >
            <p>
              Every night, nap and correction goes, here, on your server and on your other devices.
              This cannot be undone.
            </p>
          </ConfirmDelete>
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
      <StorageProtectionPanel />
    </>
  );
}
