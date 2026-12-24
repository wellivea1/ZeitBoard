import {
  hideDesktopWindow,
  loadStartupSettings,
  quitDesktop,
  reopening,
  saveStartupSettings,
  waits,
} from "../../data/startup";
import { useSystemStatus } from "../../state/useSystemStatus";
import { SettingRow, SettingsGroup, SettingSwitch } from "./SettingRow";

export function StartupSettings() {
  const { status, busy, error, run } = useSystemStatus(loadStartupSettings);
  const on = status?.registered ?? false;
  // Until it is known, and before it is first turned on, hidden is the usual way.
  const hidden = status?.registered && status.matchesCurrent ? status.startHidden : true;
  const save = (enabled: boolean, startHidden: boolean) =>
    void run(() => saveStartupSettings(enabled, startHidden));

  return (
    <SettingsGroup title="Starting and closing">
      {status && !status.available ? (
        // On some systems, or for a data profile of its own, ZeitBoard cannot
        // register itself, and the desktop says what can instead.
        <SettingRow title="Start when I sign in" about={status.message} />
      ) : status || !error ? (
        <>
          <SettingSwitch
            title="Start when I sign in"
            checked={on}
            disabled={busy || !status}
            onChange={(enabled) => save(enabled, hidden)}
          />
          {on && !status?.matchesCurrent && (
            <SettingRow title="Another copy of ZeitBoard starts now">
              <button
                className="button secondary compact"
                type="button"
                disabled={busy}
                onClick={() => save(true, hidden)}
              >
                Start this one instead
              </button>
            </SettingRow>
          )}
          <SettingSwitch
            title="Start with the window hidden"
            about={status ? `It waits ${waits(status)}${reopening(status)}` : undefined}
            checked={hidden}
            disabled={busy || !on}
            onChange={(startHidden) => save(true, startHidden)}
          />
        </>
      ) : null}
      {status && (
        <SettingRow
          title="Closing the window"
          about={
            status.goesOn
              ? `ZeitBoard goes on ${waits(status)}${reopening(status)}`
              : "ZeitBoard quits, because it could not put its icon beside the clock"
          }
        >
          <span className="row-words">
            {status.goesOn && (
              <button
                type="button"
                data-quiet
                disabled={busy}
                onClick={() => void run(hideDesktopWindow)}
              >
                Hide the window
              </button>
            )}
            <button type="button" data-quiet disabled={busy} onClick={() => void run(quitDesktop)}>
              Quit ZeitBoard
            </button>
          </span>
        </SettingRow>
      )}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </SettingsGroup>
  );
}
