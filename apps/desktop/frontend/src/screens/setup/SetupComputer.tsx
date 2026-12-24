import { loadStartupSettings, saveStartupSettings } from "../../data/startup";
import { useSystemStatus } from "../../state/useSystemStatus";
import { SettingSwitch } from "../settings/SettingRow";

/** Starting with the computer. Nothing is on until it is ticked. */
export function SetupComputer({ busy, onFinish }: { busy: boolean; onFinish: () => void }) {
  const startup = useSystemStatus(loadStartupSettings);
  const { status } = startup;
  return (
    <div className="setup-computer">
      {status?.available && (
        <SettingSwitch
          title="Start ZeitBoard when I sign in"
          about="It waits beside the clock, so your phone can reach it and reminders come"
          checked={status.registered && status.matchesCurrent}
          disabled={startup.busy}
          onChange={(on) => void startup.run(() => saveStartupSettings(on, true))}
        />
      )}
      {startup.error && (
        <p className="form-error" role="alert">
          {startup.error}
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
