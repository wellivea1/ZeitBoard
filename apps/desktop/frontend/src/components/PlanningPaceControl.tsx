import { useState } from "react";
import {
  loadPlanningPace,
  paces,
  savePlanningPace,
  type PaceName,
  type PlanningPace,
} from "../data/planningPace";
import { useLoaded } from "../state/useLoaded";

// How full a day the suggestions make, chosen beside them.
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
    <div className="planning-pace">
      <label htmlFor="planning-pace">Pace</label>
      <select
        id="planning-pace"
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
      {error && <span role="alert">{error}</span>}
    </div>
  );
}
