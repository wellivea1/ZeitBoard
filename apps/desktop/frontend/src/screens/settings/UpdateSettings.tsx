import { useState } from "react";
import {
  addZeitBoard,
  loadUpdate,
  lookForUpdate,
  openUpdatePage,
  setDailyUpdates,
  updateChangedEvent,
  type Update,
} from "../../data/updates";
import { useLoaded } from "../../state/useLoaded";
import { Licences } from "./Licences";
import { RemoveZeitBoard } from "./RemoveZeitBoard";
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
  const [licences, setLicences] = useState(false);
  if (!update) return null;

  const failed = (reason: unknown) => {
    setBusy(false);
    setError(reason instanceof Error ? reason.message : "That did not finish. Try again.");
  };
  const run = (work: () => Promise<Update>) => {
    setBusy(true);
    setError("");
    void work().then((next) => {
      setBusy(false);
      set(next);
    }, failed);
  };
  return (
    <SettingsGroup title="This version">
      <SettingRow
        title={`ZeitBoard ${update.version}`}
        about={
          update.newest ? `${update.newest} is out` : update.asked ? "The newest one" : undefined
        }
      >
        {update.licences && (
          <span className="row-words">
            <button
              type="button"
              data-quiet
              aria-expanded={licences}
              onClick={() => setLicences(!licences)}
            >
              Licences
            </button>
          </span>
        )}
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
      {licences && <Licences />}
      <DailyUpdates
        update={update}
        busy={busy}
        onChange={(daily) => run(() => setDailyUpdates(daily))}
      />
      {update.addable && (
        <SettingRow
          title="Add ZeitBoard to your applications"
          about="Its file moves to the folder for your own programs, and ZeitBoard opens again"
        >
          <button
            className="button secondary compact"
            type="button"
            disabled={busy}
            onClick={() => {
              setBusy(true);
              setError("");
              // ZeitBoard closes when it worked, and the window with it.
              addZeitBoard().catch(failed);
            }}
          >
            Add it
          </button>
        </SettingRow>
      )}
      {update.removable && <RemoveZeitBoard />}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </SettingsGroup>
  );
}
