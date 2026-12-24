import { useState } from "react";
import {
  loadUpdate,
  lookForUpdate,
  openUpdatePage,
  setDailyUpdates,
  updateChangedEvent,
  type Update,
} from "../../data/updates";
import { useLoaded } from "../../state/useLoaded";
import { SettingRow, SettingsGroup, SettingSwitch } from "./SettingRow";

/** One tick: ZeitBoard asks about new versions, and what that tells anyone. */
export function DailyUpdates({
  update,
  busy,
  onChange,
}: {
  update: Update;
  busy: boolean;
  onChange: (daily: boolean) => void;
}) {
  return (
    <SettingSwitch
      title="Tell me about new versions"
      about="ZeitBoard asks GitHub once a day, and sends nothing about you"
      checked={update.daily}
      disabled={busy}
      onChange={onChange}
    />
  );
}

/** Which ZeitBoard this is, and whether there is a newer one. */
export function UpdateSettings() {
  const { data: update, set } = useLoaded<Update | null>(loadUpdate, {
    events: [updateChangedEvent],
    fallback: () => null,
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  if (!update) return null;

  const run = (work: () => Promise<Update>) => {
    setBusy(true);
    setError("");
    void work().then(
      (next) => {
        setBusy(false);
        set(next);
      },
      (reason: unknown) => {
        setBusy(false);
        setError(reason instanceof Error ? reason.message : "That did not finish. Try again.");
      },
    );
  };
  return (
    <SettingsGroup title="This version">
      <SettingRow
        title={`ZeitBoard ${update.version}`}
        about={
          update.newest ? `${update.newest} is out` : update.asked ? "The newest one" : undefined
        }
      >
        {update.newest ? (
          <button
            className="button secondary compact"
            type="button"
            onClick={() => void openUpdatePage().catch(() => undefined)}
          >
            Open the download
          </button>
        ) : (
          <button
            className="button secondary compact"
            type="button"
            disabled={busy}
            onClick={() => run(lookForUpdate)}
          >
            {busy ? "Looking…" : "Look for a newer one"}
          </button>
        )}
      </SettingRow>
      <DailyUpdates
        update={update}
        busy={busy}
        onChange={(daily) => run(() => setDailyUpdates(daily))}
      />
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </SettingsGroup>
  );
}
