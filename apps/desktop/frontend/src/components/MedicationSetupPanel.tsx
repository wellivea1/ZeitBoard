import { ConfirmDelete } from "./ConfirmDelete";
import { useState, type FormEvent } from "react";
import {
  type MedicationDefinition,
  type MedicationInput,
  type MedicationScheduleInput,
  type MedicationUpdateInput,
} from "../data/medications";
import { MedicationScheduleEditor } from "./MedicationScheduleEditor";
import { localZone } from "../utils/civilTime";
import { sentence } from "../utils/words";

const emptyMedication: MedicationInput = { label: "", form: "", strengthLabel: "" };

/** A medication as it is saved back. */
function updateOf(medication: MedicationDefinition): MedicationUpdateInput {
  return {
    medicationId: medication.medicationId,
    revision: medication.revision,
    label: medication.label.trim(),
    form: medication.form?.trim() ?? "",
    strengthLabel: medication.strengthLabel?.trim() ?? "",
    active: medication.active,
    startedLocal: medication.startedLocal ?? "",
    startedZoneId: medication.startedZoneId ?? "",
  };
}

function MedicationErasurePanel({
  medication,
  busy,
  onDelete,
  onClose,
}: {
  medication: MedicationDefinition;
  busy: boolean;
  onDelete: (medicationId: string) => Promise<void>;
  onClose: () => void;
}) {
  return (
    <ConfirmDelete
      question={`Delete ${medication.label} for good?`}
      action="Delete medication"
      busy={busy}
      onConfirm={() => void onDelete(medication.medicationId).then(onClose, () => undefined)}
      onCancel={onClose}
    >
      <p>
        This deletes it and every dose recorded for it, on all your devices. To stop using it but
        keep its history, archive it instead.
      </p>
    </ConfirmDelete>
  );
}

function MedicationEditor({
  medication,
  busy,
  onUpdate,
  onClose,
}: {
  medication: MedicationDefinition;
  busy: boolean;
  onUpdate: (input: MedicationUpdateInput) => Promise<void>;
  onClose: () => void;
}) {
  const [draft, setDraft] = useState(medication);
  const set = (change: Partial<MedicationDefinition>) =>
    setDraft((current) => ({ ...current, ...change }));
  const changeStart = (startedLocal: string) =>
    set({
      startedLocal: startedLocal || undefined,
      startedZoneId: startedLocal ? draft.startedZoneId || localZone() : undefined,
    });
  const save = (event: FormEvent) => {
    event.preventDefault();
    if (!draft.label.trim() || busy) return;
    void onUpdate(updateOf(draft)).then(onClose, () => undefined);
  };

  return (
    <form className="sleep-entry-fields" role="region" aria-label="Edit medication" onSubmit={save}>
      <label>
        Name
        <input
          value={draft.label}
          maxLength={120}
          disabled={busy}
          onChange={(event) => set({ label: event.target.value })}
        />
      </label>
      <label>
        Form
        <input
          value={draft.form ?? ""}
          maxLength={80}
          disabled={busy}
          onChange={(event) => set({ form: event.target.value })}
        />
      </label>
      <label>
        Strength
        <input
          value={draft.strengthLabel ?? ""}
          maxLength={80}
          disabled={busy}
          onChange={(event) => set({ strengthLabel: event.target.value })}
        />
      </label>
      <label>
        Started (optional)
        <input
          type="datetime-local"
          value={draft.startedLocal ?? ""}
          disabled={busy}
          onChange={(event) => changeStart(event.target.value)}
        />
      </label>
      {draft.startedLocal && (
        <label>
          Time zone
          <input
            value={draft.startedZoneId ?? ""}
            disabled={busy}
            placeholder="America/New_York"
            onChange={(event) => set({ startedZoneId: event.target.value })}
          />
        </label>
      )}
      <p className="sleep-entry-hint">
        With a start, a report can show your sleep before and after.{" "}
        {draft.startedLocal && (
          <button
            className="text-link"
            type="button"
            disabled={busy}
            onClick={() => changeStart("")}
          >
            Clear the start
          </button>
        )}
      </p>
      <div className="sleep-entry-submit">
        <button className="button primary" type="submit" disabled={busy || !draft.label.trim()}>
          Save changes
        </button>
        <button className="button ghost" type="button" disabled={busy} onClick={onClose}>
          Cancel
        </button>
        <label className="check-row">
          <input
            type="checkbox"
            checked={draft.active}
            disabled={busy}
            onChange={(event) => set({ active: event.target.checked })}
          />
          Offer it when I record a dose
        </label>
      </div>
    </form>
  );
}

/** One medication on one row, and what one of its words opens under it. */
function MedicationRow({
  medication,
  busy,
  onUpdate,
  onSchedule,
  onDelete,
}: {
  medication: MedicationDefinition;
  busy: boolean;
  onUpdate: (input: MedicationUpdateInput) => Promise<void>;
  onSchedule: (input: MedicationScheduleInput) => Promise<void>;
  onDelete: (medicationId: string) => Promise<void>;
}) {
  const [open, setOpen] = useState<"Edit" | "Schedule" | "Delete" | "">("");
  const close = () => setOpen("");
  const opens = (what: "Edit" | "Schedule" | "Delete") => (
    <button
      type="button"
      data-quiet
      disabled={busy}
      aria-label={`${what} ${medication.label}`}
      aria-expanded={open === what}
      onClick={() => setOpen(open === what ? "" : what)}
    >
      {what}
    </button>
  );
  const archive = medication.active ? "Archive" : "Bring back";
  return (
    <article data-active={medication.active || undefined}>
      <strong>{medication.label}</strong>
      <span>
        {sentence(
          [
            !medication.active && "archived",
            medication.detailLabel,
            medication.schedule?.summary ?? "no set times",
            `${medication.eventCount} ${medication.eventCount === 1 ? "dose" : "doses"} recorded`,
            medication.startedLabel && `started ${medication.startedLabel}`,
          ]
            .filter(Boolean)
            .join(" · "),
        )}
      </span>
      <span className="row-words">
        {opens("Edit")}
        {opens("Schedule")}
        <button
          type="button"
          data-quiet
          disabled={busy}
          aria-label={`${archive} ${medication.label}`}
          onClick={() =>
            void onUpdate(updateOf({ ...medication, active: !medication.active })).catch(
              () => undefined,
            )
          }
        >
          {archive}
        </button>
        {opens("Delete")}
      </span>
      {open === "Edit" && (
        <MedicationEditor medication={medication} busy={busy} onUpdate={onUpdate} onClose={close} />
      )}
      {open === "Schedule" && (
        <MedicationScheduleEditor
          key={medication.revision}
          medication={medication}
          busy={busy}
          onSave={onSchedule}
          onCancel={close}
        />
      )}
      {open === "Delete" && (
        <MedicationErasurePanel
          medication={medication}
          busy={busy}
          onDelete={onDelete}
          onClose={close}
        />
      )}
    </article>
  );
}

export function MedicationSetupPanel({
  medications,
  available,
  busy,
  onAdd,
  onUpdate,
  onSchedule,
  onDelete,
}: {
  medications: MedicationDefinition[];
  available: boolean;
  busy: boolean;
  onAdd: (input: MedicationInput) => Promise<void>;
  onUpdate: (input: MedicationUpdateInput) => Promise<void>;
  onSchedule: (input: MedicationScheduleInput) => Promise<void>;
  onDelete: (medicationId: string) => Promise<void>;
}) {
  const [draft, setDraft] = useState<MedicationInput>(emptyMedication);
  const [addOpen, setAddOpen] = useState(false);

  const add = (event: FormEvent) => {
    event.preventDefault();
    if (!draft.label.trim() || busy || !available) return;
    void onAdd({
      label: draft.label.trim(),
      form: draft.form.trim(),
      strengthLabel: draft.strengthLabel.trim(),
    }).then(
      () => setDraft(emptyMedication),
      () => undefined,
    );
  };

  return (
    <section className="medication-definition-rail" aria-label="Your medications">
      <section aria-labelledby="medication-list-title">
        <div className="plan-section-head">
          <h2 id="medication-list-title">
            Your medications <span className="count">{medications.length}</span>
          </h2>
        </div>
        {medications.length === 0 ? (
          <p className="plan-empty">None yet.</p>
        ) : (
          <div className="medication-definition-list">
            {medications.map((medication) => (
              <MedicationRow
                medication={medication}
                busy={busy}
                onUpdate={onUpdate}
                onSchedule={onSchedule}
                onDelete={onDelete}
                key={medication.medicationId}
              />
            ))}
          </div>
        )}
      </section>

      {/* With none listed, adding one is the only thing to do here, so the
          form is already open. */}
      <details
        className="medication-add fold"
        open={medications.length === 0 || addOpen}
        onToggle={(event) => setAddOpen(event.currentTarget.open)}
      >
        <summary>Add a medication</summary>
        <form className="sleep-entry-fields" aria-label="Add medication" onSubmit={add}>
          <label>
            Name
            <input
              value={draft.label}
              maxLength={120}
              autoComplete="off"
              disabled={!available || busy}
              placeholder="Any name you will recognise"
              onChange={(event) =>
                setDraft((current) => ({ ...current, label: event.target.value }))
              }
            />
          </label>
          <label>
            Form
            <input
              value={draft.form}
              maxLength={80}
              disabled={!available || busy}
              placeholder="Optional"
              onChange={(event) =>
                setDraft((current) => ({ ...current, form: event.target.value }))
              }
            />
          </label>
          <label>
            Strength
            <input
              value={draft.strengthLabel}
              maxLength={80}
              disabled={!available || busy}
              placeholder="Optional"
              onChange={(event) =>
                setDraft((current) => ({ ...current, strengthLabel: event.target.value }))
              }
            />
          </label>
          {/* Said where one is added, because someone may count on it. */}
          <p className="sleep-entry-hint">
            ZeitBoard does not check doses, or medications against each other.
          </p>
          <div className="sleep-entry-submit">
            <button
              className="button primary"
              type="submit"
              disabled={!available || busy || !draft.label.trim()}
            >
              Add medication
            </button>
          </div>
        </form>
      </details>
    </section>
  );
}
