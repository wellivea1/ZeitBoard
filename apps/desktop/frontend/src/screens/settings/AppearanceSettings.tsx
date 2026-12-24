import { useAppearanceContext } from "../../theme/AppearanceProvider";
import { themePresets, type ThemePreference } from "../../theme/theme";
import type { NightPreset } from "../../theme/nightMode";
import { SettingRow, SettingSwitch } from "./SettingRow";

const nightPresets: { id: NightPreset; label: string }[] = [
  { id: "amber", label: "Amber (glasses)" },
  { id: "black", label: "Pitch black" },
  { id: "dark", label: "Dark" },
];

/** How the window looks, by day and by night. */
export function AppearanceSettings() {
  const {
    theme,
    reducedStimulation,
    setTheme,
    setReducedStimulation,
    nightRule,
    setNightRule,
    nightActive,
    nightSource,
    clockStatus,
  } = useAppearanceContext();

  const nightStatus = !nightRule.enabled
    ? ""
    : nightActive
      ? nightSource === "forecast"
        ? "On now, because you are likely to sleep soon or be asleep"
        : "On now, by the times below, as there is no forecast"
      : nightSource === "forecast"
        ? "Off until you are likely to sleep soon"
        : nightSource === "civil"
          ? "Off until the time below, as there is no forecast"
          : clockStatus === "estimated"
            ? "Waiting for the next forecast"
            : "Off, because there is no forecast and no times are set below";

  return (
    <>
      <fieldset className="appearance-picker">
        <legend className="sr-only">Look</legend>
        {themePresets.map((preset) => (
          <label className="appearance-option" data-preset={preset.id} key={preset.id}>
            <input
              type="radio"
              name="appearance"
              value={preset.id}
              checked={theme === preset.id}
              onChange={(event) => setTheme(event.target.value as ThemePreference)}
            />
            <span className="appearance-preview" aria-hidden="true">
              <i className="appearance-preview-rail" />
              <i className="appearance-preview-content">
                <b />
                <b />
                <b />
              </i>
            </span>
            <span>{preset.label}</span>
          </label>
        ))}
      </fieldset>
      <SettingSwitch
        title="Reduced stimulation"
        about="Less movement, colour and contrast"
        checked={reducedStimulation}
        onChange={setReducedStimulation}
      />
      <SettingSwitch
        title="A night look that follows your rhythm"
        about={nightStatus || "Switches before you are likely to sleep, and back after you wake"}
        checked={nightRule.enabled}
        onChange={(enabled) => setNightRule({ ...nightRule, enabled })}
      />
      {nightRule.enabled && (
        <>
          <SettingRow
            title="Night look"
            field={(props) => (
              <select
                {...props}
                value={nightRule.preset}
                onChange={(event) =>
                  setNightRule({ ...nightRule, preset: event.target.value as NightPreset })
                }
              >
                {nightPresets.map((preset) => (
                  <option value={preset.id} key={preset.id}>
                    {preset.label}
                  </option>
                ))}
              </select>
            )}
          />
          <SettingRow
            title="Hours before likely sleep"
            field={(props) => (
              <input
                {...props}
                type="number"
                min={0}
                max={12}
                value={nightRule.leadHours}
                onChange={(event) =>
                  setNightRule({ ...nightRule, leadHours: Number(event.target.value) })
                }
              />
            )}
          />
          <SettingRow title="When there is no forecast">
            <input
              type="time"
              aria-label="Starts at, when there is no forecast"
              value={nightRule.fallbackStartLocal}
              onChange={(event) =>
                setNightRule({ ...nightRule, fallbackStartLocal: event.target.value })
              }
            />
            to
            <input
              type="time"
              aria-label="Ends at, when there is no forecast"
              value={nightRule.fallbackEndLocal}
              onChange={(event) =>
                setNightRule({ ...nightRule, fallbackEndLocal: event.target.value })
              }
            />
          </SettingRow>
        </>
      )}
    </>
  );
}
