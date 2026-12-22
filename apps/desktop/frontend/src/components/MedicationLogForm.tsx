import { useState, type FormEvent } from "react";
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
  const [status, setStatus] = useState<MedicationEventStatus>("taken");
  const [scheduled, setScheduled] = useState(false);
  const [note, setNote] = useState("");
  const selectedMedicationId = active.some((medication) => medication.medicationId === medicationId)
    ? medicationId
    : (active[0]?.medicationId ?? "");

  const submit = (event: FormEvent) => {
    event.preventDefault();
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

  return (
    <section className="medication-log-section" aria-label="Record a dose with its time">
      {active.length === 0 ? (
        <p className="medication-log-unavailable">
          Add a medication first, or bring one back from the archive.
        </p>
      ) : (
        <form className="medication-log-form" onSubmit={submit}>
          <label className="medication-log-medication">
            <span>Medication</span>
            <select
              value={selectedMedicationId}
              disabled={!available || busy}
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
            <span>When</span>
            <input
              type="datetime-local"
              value={doseLocal}
              disabled={!available || busy}
              onChange={(event) => setDoseLocal(event.target.value)}
            />
          </label>
          <label>
            <span>Time zone</span>
            <input
              value={zoneId}
              disabled={!available || busy}
              onChange={(event) => setZoneID(event.target.value)}
            />
          </label>
          <fieldset className="medication-status-field">
            <legend>What happened</legend>
            <label>
              <input
                type="radio"
                name="medication-status"
                value="taken"
                checked={status === "taken"}
                disabled={!available || busy}
                onChange={() => setStatus("taken")}
              />
              <span>Taken</span>
            </label>
            <label>
              <input
                type="radio"
                name="medication-status"
                value="skipped"
                checked={status === "skipped"}
                disabled={!available || busy}
                onChange={() => setStatus("skipped")}
              />
              <span>Skipped</span>
            </label>
          </fieldset>
          <label className="medication-log-note">
            <span>Note (optional)</span>
            <input
              value={note}
              maxLength={500}
              disabled={!available || busy}
              onChange={(event) => setNote(event.target.value)}
            />
          </label>
          <label className="medication-check-row medication-scheduled-check">
            <input
              type="checkbox"
              checked={scheduled}
              disabled={!available || busy}
              onChange={(event) => setScheduled(event.target.checked)}
            />
            <span>This was a scheduled dose</span>
          </label>
          <button
            className="button primary compact medication-log-submit"
            type="submit"
            disabled={!available || busy || !selectedMedicationId}
          >
            {busy ? "Recording…" : `Record as ${status}`}
          </button>
        </form>
      )}
    </section>
  );
}
