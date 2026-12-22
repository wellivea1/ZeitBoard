import { useAppearanceContext } from "../../theme/AppearanceProvider";
import { themePresets, type ThemePreference } from "../../theme/theme";
import type { NightPreset } from "../../theme/nightMode";

const nightPresets: { id: NightPreset; label: string }[] = [
  { id: "amber", label: "Amber (glasses)" },
  { id: "black", label: "Pitch black" },
  { id: "dark", label: "Dark" },
];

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
        ? "On now, because you are likely to sleep soon or be asleep."
        : "On now, by the times below. There is no forecast just now."
      : nightSource === "forecast"
        ? "Off until you are likely to sleep soon."
        : nightSource === "civil"
          ? "Off until the time below. There is no forecast just now."
          : clockStatus === "estimated"
            ? "Waiting for the next forecast."
            : "Off, because there is no forecast and no times are set below.";

  return (
    <section className="settings-section">
      <div>
        <h2>Appearance</h2>
      </div>
      <fieldset className="appearance-picker">
        <legend>Look</legend>
        <div className="appearance-options">
          {themePresets.map((preset) => (
            <label
              className="appearance-option"
              data-preset={preset.id}
              data-selected={theme === preset.id || undefined}
              key={preset.id}
            >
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
              <span className="appearance-option-copy">
                <strong>{preset.label}</strong>
                <small>{preset.hint}</small>
              </span>
            </label>
          ))}
        </div>
      </fieldset>
      <label className="toggle-row settings-row">
        <span>
          <strong>Reduced stimulation</strong>
          <small>Less movement, softer colours and less contrast. Works with every look.</small>
        </span>
        <input
          type="checkbox"
          checked={reducedStimulation}
          onChange={(event) => setReducedStimulation(event.target.checked)}
        />
      </label>

      <label className="toggle-row settings-row">
        <span>
          <strong>A night look that follows your rhythm</strong>
          <small>
            Switches before you are likely to sleep and back after you wake, moving with the
            forecast. It is a display setting, not light therapy.
          </small>
        </span>
        <input
          type="checkbox"
          checked={nightRule.enabled}
          onChange={(event) => setNightRule({ ...nightRule, enabled: event.target.checked })}
        />
      </label>
      {nightRule.enabled && (
        <div className="night-rule-fields">
          <label>
            Night look
            <select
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
          </label>
          <label>
            Hours before likely sleep
            <input
              type="number"
              min={0}
              max={12}
              value={nightRule.leadHours}
              onChange={(event) =>
                setNightRule({ ...nightRule, leadHours: Number(event.target.value) })
              }
            />
          </label>
          <label>
            Starts at, when there is no forecast
            <input
              type="time"
              value={nightRule.fallbackStartLocal}
              onChange={(event) =>
                setNightRule({ ...nightRule, fallbackStartLocal: event.target.value })
              }
            />
          </label>
          <label>
            Ends at, when there is no forecast
            <input
              type="time"
              value={nightRule.fallbackEndLocal}
              onChange={(event) =>
                setNightRule({ ...nightRule, fallbackEndLocal: event.target.value })
              }
            />
          </label>
          <p className="settings-copy" role="status">
            {nightStatus}
          </p>
        </div>
      )}
    </section>
  );
}
