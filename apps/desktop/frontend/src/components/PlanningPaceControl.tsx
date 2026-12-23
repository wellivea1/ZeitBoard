import { useState } from "react";
import {
  loadPlanningPace,
  paces,
  savePlanningPace,
  type PaceName,
  type PlanningPace,
} from "../data/planningPace";
import { useLoaded } from "../state/useLoaded";
import { Icon } from "./Icon";

/** How full a day the suggestions make, chosen on their heading's line. */
export function PlanningPaceControl() {
  const { data, set } = useLoaded<PlanningPace | null>(loadPlanningPace, { fallback: () => null });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  if (!data) return null;
  const change = async (pace: PaceName) => {
    setBusy(true);
    setError("");
    try {
      set(await savePlanningPace(pace, data.revision));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "The pace could not be changed.");
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      {error && <span role="alert">{error}</span>}
      {/* Closed, it says which pace; the list it opens says what each one means. */}
      <span className="quiet-select">
        <span aria-hidden="true">
          {paces.find((pace) => pace.name === data.pace)?.label.split(":")[0]} pace
          <Icon name="chevron" />
        </span>
        <select
          aria-label="Pace"
          value={data.pace}
          disabled={busy}
          onChange={(event) => void change(event.target.value as PaceName)}
        >
          {paces.map((pace) => (
            <option key={pace.name} value={pace.name}>
              {pace.label}
            </option>
          ))}
        </select>
      </span>
    </>
  );
}
