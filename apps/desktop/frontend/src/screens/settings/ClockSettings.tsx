import { useEffect, useState } from "react";
import {
  clockChangedEvent,
  loadClockSetting,
  saveClockSetting,
  type ClockPreference,
  type ClockSetting,
} from "../../data/clock";
import { timeOfDay } from "../../utils/relativeTime";
import { setWindowClock, type Clock } from "../../utils/windowClock";
import { SettingRow } from "./SettingRow";

// Which clock times are written on (ADR-0057). Each choice shows the same
// afternoon on its own clock, so the difference is read, not described.

const sample = (clock: Clock) => timeOfDay(15, 40, clock);

interface Choice {
  preference: ClockPreference;
  title: string;
}

const FIXED_CHOICES: Choice[] = [
  { preference: "12", title: "12-hour" },
  { preference: "24", title: "24-hour" },
];

// What following the computer means: Windows' regional format, or what a
// desktop on Linux is set to; outside the app, the browser's language; elsewhere
// nothing, so it is the clock ZeitBoard writes until another is chosen.
const followed: Record<string, string> = {
  windows: "As Windows does",
  linux: "As your desktop does",
  "": "As this browser does",
};
function systemChoice({ platform }: ClockSetting): Choice {
  return { preference: "system", title: followed[platform] ?? "ZeitBoard's default" };
}

export function ClockSettings() {
  const [setting, setSetting] = useState<ClockSetting>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  useEffect(() => {
    let current = true;
    const load = () =>
      void loadClockSetting().then((loaded) => {
        if (!current) return;
        // A desktop that does not answer is not stood in for, as the browser's
        // clock would claim to be Windows' on any system.
        if (loaded) setSetting(loaded);
        else setError("The clock setting could not be read. The window keeps the clock it has.");
      });
    load();
    // A clock chosen on the owner's phone is followed here (ADR-0074).
    window.addEventListener(clockChangedEvent, load);
    return () => {
      current = false;
      window.removeEventListener(clockChangedEvent, load);
    };
  }, []);

  const choose = async (preference: ClockPreference) => {
    if (!setting || busy || preference === setting.preference) return;
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const saved = await saveClockSetting(preference, setting.revision);
      setSetting(saved);
      setWindowClock(saved.clock);
      if (saved.conflict) {
        setMessage("The clock was changed elsewhere, so that choice was kept and yours was not.");
      }
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "The clock could not be saved.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      {setting && (
        <SettingRow
          title="Clock"
          about={message}
          field={(props) => (
            <select
              {...props}
              value={setting.preference}
              disabled={busy}
              onChange={(event) => void choose(event.target.value as ClockPreference)}
            >
              {[systemChoice(setting), ...FIXED_CHOICES].map((choice) => (
                <option value={choice.preference} key={choice.preference}>
                  {choice.title},{" "}
                  {sample(choice.preference === "system" ? setting.system : choice.preference)}
                </option>
              ))}
            </select>
          )}
        />
      )}
      {(error || setting?.message) && (
        <p className="form-error" role="alert">
          {error || setting?.message}
        </p>
      )}
    </>
  );
}
