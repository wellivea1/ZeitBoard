import { useState } from "react";
import {
  activityState,
  deleteActivityData,
  loadActivityCollection,
  neverRecordedHere,
  saveActivityDataExport,
  setActivityCollection,
  setPowerLogReading,
  type ActivityCollection,
} from "../../data/activityCollection";
import { ConfirmDelete } from "../../components/ConfirmDelete";
import { deleteWord } from "../../data/deletion";
import { useSystemStatus } from "../../state/useSystemStatus";
import { localZone } from "../../utils/civilTime";
import { SettingRow, SettingsGroup, SettingSwitch } from "./SettingRow";

const title = "Record when this computer is in use";

/** Windows' own log of sleep, wake, shutdown and start (ADR-0060), in words. */
function powerLogWords({ enabled, powerLog }: ActivityCollection) {
  const what =
    "From Windows' own log, going back months: when this computer slept, woke, shut down and started, and nothing else.";
  if (!powerLog.enabled) return enabled ? what : `${what} Turn on the recording above first.`;
  const read =
    powerLog.entries > 0
      ? `${powerLog.entries} ${powerLog.entries === 1 ? "time" : "times"}, from ${powerLog.sinceLabel}.`
      : "Nothing read yet.";
  return enabled ? read : `${read} Paused while the recording above is off.`;
}

/** The records kept so far: exported to a private file, or deleted for good. */
function RecordedSoFar({
  count,
  busy,
  onExport,
  onDelete,
}: {
  count: number;
  busy: boolean;
  onExport: () => void;
  onDelete: () => Promise<void>;
}) {
  const [deleting, setDeleting] = useState(false);
  if (count === 0) return <SettingRow title="Recorded so far" about="Nothing yet" />;
  return (
    <>
      <SettingRow
        title="Recorded so far"
        about={`${count} ${count === 1 ? "time" : "times"}. An exported file shows exactly when this computer was in use.`}
      >
        <span className="row-words">
          <button
            type="button"
            data-quiet
            disabled={busy}
            aria-label="Export activity"
            onClick={onExport}
          >
            Export
          </button>
          <button
            type="button"
            data-quiet
            disabled={busy}
            aria-label="Delete activity"
            onClick={() => setDeleting(true)}
          >
            Delete
          </button>
        </span>
      </SettingRow>
      {deleting && (
        <ConfirmDelete
          question="Delete all the desktop activity for good?"
          action="Delete it all"
          busy={busy}
          onConfirm={() => void onDelete().then(() => setDeleting(false))}
          onCancel={() => setDeleting(false)}
        >
          <p>The recording is turned off too.</p>
        </ConfirmDelete>
      )}
    </>
  );
}

export function ActivityCollectionSettings() {
  const { status, busy, error, message, run } = useSystemStatus(loadActivityCollection);
  const state = activityState(status);
  // The times are this computer's, so they are kept on its own clock.
  const start = () => void run(() => setActivityCollection(true, localZone()));
  const stop = () => void run(() => setActivityCollection(false, status?.zoneId ?? localZone()));

  if (neverRecordedHere(status)) return null;
  return (
    <SettingsGroup title="Desktop activity">
      {status && state === "unavailable" ? (
        // Nothing here could turn it on, so nothing is offered but turning off
        // what was left on, as in a data folder brought from Windows.
        <SettingRow title={title} about="ZeitBoard cannot record this on this system">
          {status.enabled && (
            <button
              className="button secondary compact"
              type="button"
              disabled={busy}
              onClick={stop}
            >
              Stop recording
            </button>
          )}
        </SettingRow>
      ) : status || !error ? (
        <SettingSwitch
          title={title}
          about="Active, idle or locked, while ZeitBoard runs, and nothing else. It never leaves this computer."
          checked={status?.enabled ?? false}
          disabled={busy || !status}
          onChange={(on) => (on ? start() : stop())}
        />
      ) : null}
      {status && state === "stopped" && (
        <SettingRow title="It has stopped" about={status.lastError}>
          <button
            className="button secondary compact"
            type="button"
            disabled={busy}
            onClick={start}
          >
            Try again
          </button>
        </SettingRow>
      )}
      {status?.powerLog.supported && (
        <SettingSwitch
          title="Read sleep and wake from Windows"
          about={powerLogWords(status)}
          checked={status.powerLog.enabled}
          disabled={busy || (!status.powerLog.enabled && !status.enabled)}
          onChange={(on) => void run(() => setPowerLogReading(on))}
        />
      )}
      {status && (
        <RecordedSoFar
          count={status.recordCount}
          busy={busy}
          onExport={() => void run(saveActivityDataExport)}
          onDelete={() => run(() => deleteActivityData(deleteWord))}
        />
      )}
      {(error || status?.powerLog.lastError) && (
        <p className="form-error" role="alert">
          {error || status?.powerLog.lastError}
        </p>
      )}
      <p className="form-status" role="status">
        {message}
      </p>
    </SettingsGroup>
  );
}
