import { useState } from "react";
import type {
  MedicationDefinition,
  MedicationEventInput,
  MedicationEventStatus,
} from "../data/medications";
import { localZone } from "../utils/civilTime";

function localInputNow() {
  const now = new Date();
  return new Date(now.getTime() - now.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

export function MedicationLogForm({
  medications,
  available,
  busy,
  onLog,
}: {
  medications: MedicationDefinition[];
  available: boolean;
  busy: boolean;
  onLog: (input: MedicationEventInput) => Promise<void>;
}) {
  const active = medications.filter((medication) => medication.active);
  const [medicationId, setMedicationID] = useState("");
  const [doseLocal, setDoseLocal] = useState(localInputNow);
  const [zoneId, setZoneID] = useState(localZone);
  const [scheduled, setScheduled] = useState(false);
  const [note, setNote] = useState("");
  const selectedMedicationId = active.some((medication) => medication.medicationId === medicationId)
    ? medicationId
    : (active[0]?.medicationId ?? "");

  // Each button records its own answer: the same two words as the one-tap rows.
  const record = (status: MedicationEventStatus) => {
    if (!available || busy || !selectedMedicationId || !doseLocal || !zoneId.trim()) return;
    void onLog({
      medicationId: selectedMedicationId,
      doseLocal,
      zoneId: zoneId.trim(),
      status,
      scheduled,
      note: note.trim(),
    }).then(
      () => {
        setDoseLocal(localInputNow());
        setNote("");
      },
      () => undefined,
    );
  };
  const disabled = !available || busy;

  if (active.length === 0) {
    return (
      <p className="plan-empty">Add a medication first, or bring one back from the archive.</p>
    );
  }
  return (
    <form
      className="sleep-entry-fields"
      aria-label="Record a dose with its time"
      onSubmit={(event) => {
        event.preventDefault();
        record("taken");
      }}
    >
      <label>
        Medication
        <select
          value={selectedMedicationId}
          disabled={disabled}
          onChange={(event) => setMedicationID(event.target.value)}
        >
          {active.map((medication) => (
            <option value={medication.medicationId} key={medication.medicationId}>
              {medication.label}
            </option>
          ))}
        </select>
      </label>
      <label>
        When
        <input
          type="datetime-local"
          value={doseLocal}
          disabled={disabled}
          onChange={(event) => setDoseLocal(event.target.value)}
        />
      </label>
      <label>
        Time zone
        <input
          value={zoneId}
          disabled={disabled}
          onChange={(event) => setZoneID(event.target.value)}
        />
      </label>
      <label>
        Note (optional)
        <input
          value={note}
          maxLength={500}
          disabled={disabled}
          onChange={(event) => setNote(event.target.value)}
        />
      </label>
      <div className="sleep-entry-submit">
        <button className="button primary" type="submit" disabled={disabled}>
          Record as taken
        </button>
        <button
          className="button secondary"
          type="button"
          disabled={disabled}
          onClick={() => record("skipped")}
        >
          Record as skipped
        </button>
        <label className="check-row">
          <input
            type="checkbox"
            checked={scheduled}
            disabled={disabled}
            onChange={(event) => setScheduled(event.target.checked)}
          />
          It was a scheduled dose
        </label>
      </div>
    </form>
  );
}
