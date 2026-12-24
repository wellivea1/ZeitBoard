import { loadStartupSettings, reopening, saveStartupSettings, waits } from "../../data/startup";
import { loadUpdate, setDailyUpdates } from "../../data/updates";
import { useSystemStatus } from "../../state/useSystemStatus";
import { SettingSwitch } from "../settings/SettingRow";
import { DailyUpdates } from "../settings/UpdateSettings";

/** Starting with the computer, and new versions. Nothing is on until it is ticked. */
export function SetupComputer({ busy, onFinish }: { busy: boolean; onFinish: () => void }) {
  const startup = useSystemStatus(loadStartupSettings);
  const { status } = startup;
  const updates = useSystemStatus(loadUpdate);
  return (
    <div className="setup-computer">
      {status?.available && (
        <SettingSwitch
          title="Start ZeitBoard when I sign in"
          about={`It waits ${waits(status)}, so your phone can reach it and reminders come${reopening(status)}`}
          checked={status.registered && status.matchesCurrent}
          disabled={startup.busy}
          onChange={(on) => void startup.run(() => saveStartupSettings(on, true))}
        />
      )}
      {updates.status && (
        <DailyUpdates
          update={updates.status}
          busy={updates.busy}
          onChange={(daily) => void updates.run(() => setDailyUpdates(daily))}
        />
      )}
      {(startup.error || updates.error) && (
        <p className="form-error" role="alert">
          {startup.error || updates.error}
        </p>
      )}
      <div className="setup-actions">
        <button className="button primary" type="button" disabled={busy} onClick={onFinish}>
          Finish
        </button>
      </div>
    </div>
  );
}
