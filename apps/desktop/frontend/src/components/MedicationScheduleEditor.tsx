import { useState, type FormEvent } from "react";
import type { MedicationDefinition, MedicationScheduleInput } from "../data/medications";
import { localZone } from "../utils/civilTime";

type ScheduleDraft = Omit<MedicationScheduleInput, "medicationId" | "revision">;
type TimedScheduleKind = "fixed_clock" | "cycling";

function todayCivil(): string {
  const now = new Date();
  return new Date(now.getTime() - now.getTimezoneOffset() * 60_000).toISOString().slice(0, 10);
}

function draftFor(medication: MedicationDefinition): ScheduleDraft {
  const schedule = medication.schedule;
  return {
    kind: schedule?.kind ?? "none",
    zoneId: schedule?.zoneId ?? localZone(),
    civilTimes: schedule?.civilTimes ?? [],
    daysOn: schedule?.daysOn ?? 1,
    daysOff: schedule?.daysOff ?? 1,
    cycleStartedOn: schedule?.cycleStartedOn ?? todayCivil(),
    reminderEnabled: schedule?.reminderEnabled ?? false,
    clinicianRule: medication.clinicianRule ?? "",
  };
}

function timedKind(kind: ScheduleDraft["kind"]): kind is TimedScheduleKind {
  return kind === "fixed_clock" || kind === "cycling";
}

function draftError(draft: ScheduleDraft): string {
  if (draft.clinicianRule.trim().length > 500) {
    return "Keep your clinician's instructions to 500 characters.";
  }
  if (!timedKind(draft.kind)) return "";
  if (!draft.zoneId.trim()) return "Enter a time zone, such as America/New_York.";
  if (draft.civilTimes.length < 1 || draft.civilTimes.length > 8) {
    return "Enter between one and eight times.";
  }
  if (draft.civilTimes.some((value) => !value)) return "Fill in every time, or remove it.";
  if (new Set(draft.civilTimes).size !== draft.civilTimes.length) {
    return "Two of the times are the same.";
  }
  if (
    draft.kind === "cycling" &&
    (draft.daysOn < 1 ||
      draft.daysOn > 365 ||
      draft.daysOff < 1 ||
      draft.daysOff > 365 ||
      !draft.cycleStartedOn)
  ) {
    return "Enter the first day, and between 1 and 365 days on and off.";
  }
  return "";
}

interface DraftFieldsProps {
  draft: ScheduleDraft;
  disabled: boolean;
  onChange: (change: (current: ScheduleDraft) => ScheduleDraft) => void;
}

function CycleFields({ draft, disabled, onChange }: DraftFieldsProps) {
  return (
    <>
      {(
        [
          ["daysOn", "Days on"],
          ["daysOff", "Days off"],
        ] as const
      ).map(([field, label]) => (
        <label key={field}>
          {label}
          <input
            type="number"
            min={1}
            max={365}
            value={draft[field]}
            disabled={disabled}
            onChange={(event) =>
              onChange((current) => ({ ...current, [field]: Number(event.target.value) }))
            }
          />
        </label>
      ))}
      <label>
        First day on
        <input
          type="date"
          value={draft.cycleStartedOn}
          disabled={disabled}
          onChange={(event) =>
            onChange((current) => ({ ...current, cycleStartedOn: event.target.value }))
          }
        />
      </label>
    </>
  );
}

/** The set times on a line, each with a way to take it off, and one more. */
function ClockTimes({ draft, disabled, onChange }: DraftFieldsProps) {
  const set = (civilTimes: string[]) => onChange((current) => ({ ...current, civilTimes }));
  return (
    <div className="medication-times" role="group" aria-label="Times">
      {draft.civilTimes.map((value, index) => (
        <span key={`${index}-${draft.civilTimes.length}`}>
          <label>
            Time {index + 1}
            <input
              type="time"
              value={value}
              disabled={disabled}
              onChange={(event) =>
                set(
                  draft.civilTimes.map((item, itemIndex) =>
                    itemIndex === index ? event.target.value : item,
                  ),
                )
              }
            />
          </label>
          {draft.civilTimes.length > 1 && (
            <button
              className="text-link"
              type="button"
              disabled={disabled}
              aria-label={`Remove time ${index + 1}`}
              onClick={() =>
                set(draft.civilTimes.filter((_item, itemIndex) => itemIndex !== index))
              }
            >
              Remove
            </button>
          )}
        </span>
      ))}
      <button
        className="text-link"
        type="button"
        disabled={disabled || draft.civilTimes.length >= 8}
        onClick={() => set([...draft.civilTimes, "09:00"])}
      >
        Add another time
      </button>
    </div>
  );
}

export function MedicationScheduleEditor({
  medication,
  busy,
  onSave,
  onCancel,
}: {
  medication: MedicationDefinition;
  busy: boolean;
  onSave: (input: MedicationScheduleInput) => Promise<void>;
  onCancel: () => void;
}) {
  const [draft, setDraft] = useState<ScheduleDraft>(() => draftFor(medication));
  const validationError = draftError(draft);
  const isTimed = timedKind(draft.kind);

  const changeKind = (kind: ScheduleDraft["kind"]) => {
    setDraft((current) => ({
      ...current,
      kind,
      civilTimes:
        timedKind(kind) && current.civilTimes.length === 0 ? ["09:00"] : current.civilTimes,
      reminderEnabled: timedKind(kind) ? current.reminderEnabled : false,
    }));
  };

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (busy || validationError) return;
    const timed = timedKind(draft.kind);
    const cycling = draft.kind === "cycling";
    void onSave({
      medicationId: medication.medicationId,
      revision: medication.revision,
      kind: draft.kind,
      zoneId: timed ? draft.zoneId.trim() : "",
      civilTimes: timed ? [...draft.civilTimes].sort() : [],
      daysOn: cycling ? draft.daysOn : 0,
      daysOff: cycling ? draft.daysOff : 0,
      cycleStartedOn: cycling ? draft.cycleStartedOn : "",
      reminderEnabled: timed && draft.reminderEnabled,
      clinicianRule: draft.clinicianRule.trim(),
    }).then(onCancel, () => undefined);
  };

  return (
    <form
      className="sleep-entry-fields"
      role="region"
      aria-label={`Schedule for ${medication.label}`}
      onSubmit={submit}
    >
      <label>
        How it is taken
        <select
          value={draft.kind}
          disabled={busy}
          onChange={(event) => changeKind(event.target.value as ScheduleDraft["kind"])}
        >
          <option value="none">No set times</option>
          <option value="as_needed">As needed</option>
          <option value="fixed_clock">At set times</option>
          <option value="cycling">Some days on, some days off</option>
        </select>
      </label>
      {isTimed && (
        <label>
          Time zone
          <input
            value={draft.zoneId}
            maxLength={64}
            autoComplete="off"
            disabled={busy}
            onChange={(event) =>
              setDraft((current) => ({ ...current, zoneId: event.target.value }))
            }
          />
        </label>
      )}
      {draft.kind === "cycling" && (
        <CycleFields draft={draft} disabled={busy} onChange={setDraft} />
      )}
      {isTimed && <ClockTimes draft={draft} disabled={busy} onChange={setDraft} />}
      <label className="medication-instructions">
        Your clinician's instructions (optional)
        <textarea
          rows={2}
          maxLength={500}
          value={draft.clinicianRule}
          disabled={busy}
          onChange={(event) =>
            setDraft((current) => ({ ...current, clinicianRule: event.target.value }))
          }
        />
      </label>
      {validationError && <p className="form-error sleep-entry-error">{validationError}</p>}
      <div className="sleep-entry-submit">
        <button
          className="button primary"
          type="submit"
          disabled={busy || Boolean(validationError)}
        >
          {busy ? "Saving…" : "Save schedule"}
        </button>
        <button className="button ghost" type="button" disabled={busy} onClick={onCancel}>
          Cancel
        </button>
        {isTimed && (
          <label className="check-row">
            <input
              type="checkbox"
              checked={draft.reminderEnabled}
              disabled={busy}
              onChange={(event) =>
                setDraft((current) => ({ ...current, reminderEnabled: event.target.checked }))
              }
            />
            Remind me at these times, even while I am likely to be asleep
          </label>
        )}
      </div>
    </form>
  );
}
