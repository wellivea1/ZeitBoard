import { ConfirmDelete } from "./ConfirmDelete";
import { Loading } from "./Loading";
import { Pager } from "./Pager";
import { useState, type FormEvent, type ReactNode } from "react";
import {
  loadMedicationHistoryPage,
  medicationDataChangedEvent,
  type MedicationEventCorrectionInput,
  type MedicationLog,
} from "../data/medications";
import { useLoaded } from "../state/useLoaded";
import { appLocale } from "../utils/appLocale";
import { localZone, zoneWords } from "../utils/civilTime";
import { clockTime } from "../utils/relativeTime";
import { civilClock } from "../utils/sleepWording";

/** The doses in the order they come, under the day each was taken on. */
function byDay(events: MedicationLog[]) {
  const days: { date: string; events: MedicationLog[] }[] = [];
  for (const event of events) {
    const date = event.doseLocal.slice(0, 10);
    const last = days.at(-1);
    if (last?.date === date) last.events.push(event);
    else days.push({ date, events: [event] });
  }
  return days;
}

function dayName(date: string) {
  return (
    civilClock(`${date}T12:00`)?.toLocaleDateString(appLocale, {
      weekday: "short",
      month: "short",
      day: "numeric",
    }) ?? date
  );
}

/** "9:32 PM", on the dose's own clock, which is named when it is not this one. */
function doseTime(event: MedicationLog) {
  const at = civilClock(event.doseLocal);
  if (!at) return event.civilTime;
  return event.zoneId === localZone()
    ? clockTime(at)
    : `${clockTime(at)} ${zoneWords(event.zoneId)}`;
}

/** Where it fell beside sleep: "14 h after waking, 2 h 19 min before the next sleep". */
function besideSleep(event: MedicationLog) {
  return [...new Set([event.wakeRelation, event.sleepRelation])]
    .map((words) => words.charAt(0).toLowerCase() + words.slice(1))
    .join(", ");
}

function DoseEditor({
  dose,
  busy,
  onCorrect,
  onDelete,
  onClose,
}: {
  dose: MedicationLog;
  busy: boolean;
  onCorrect: (input: MedicationEventCorrectionInput) => Promise<void>;
  onDelete: (eventId: string) => Promise<void>;
  onClose: () => void;
}) {
  const [draft, setDraft] = useState(dose);
  const [erasing, setErasing] = useState(false);
  const set = (change: Partial<MedicationLog>) =>
    setDraft((current) => ({ ...current, ...change }));
  const save = (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    void onCorrect({
      eventId: draft.eventId,
      doseLocal: draft.doseLocal,
      zoneId: draft.zoneId,
      status: draft.status,
      scheduled: draft.scheduled,
      note: draft.note ?? "",
      excluded: draft.excluded,
    }).then(onClose, () => undefined);
  };
  if (erasing) {
    return (
      <ConfirmDelete
        question={`Delete ${dose.medicationLabel}, ${dose.civilTime}, for good?`}
        action="Delete dose"
        busy={busy}
        onConfirm={() => void onDelete(dose.eventId).then(onClose, () => undefined)}
        onCancel={() => setErasing(false)}
      >
        <p>The changes made to it are deleted too.</p>
      </ConfirmDelete>
    );
  }
  return (
    <form
      className="sleep-entry-fields dose-editor"
      onSubmit={save}
      aria-label={`Edit ${dose.medicationLabel}, ${dose.civilTime}`}
    >
      <label>
        When
        <input
          type="datetime-local"
          value={draft.doseLocal}
          disabled={busy}
          onChange={(event) => set({ doseLocal: event.target.value })}
        />
      </label>
      <label>
        Time zone
        <input
          value={draft.zoneId}
          disabled={busy}
          onChange={(event) => set({ zoneId: event.target.value })}
        />
      </label>
      <label>
        Status
        <select
          value={draft.status}
          disabled={busy}
          onChange={(event) => set({ status: event.target.value as MedicationLog["status"] })}
        >
          <option value="taken">Taken</option>
          <option value="skipped">Skipped</option>
        </select>
      </label>
      <label>
        Note (optional)
        <input
          value={draft.note ?? ""}
          maxLength={500}
          disabled={busy}
          onChange={(event) => set({ note: event.target.value })}
        />
      </label>
      <p className="sleep-entry-hint">
        {dose.recordedLabel}
        {dose.correctionCount > 0 &&
          `, changed ${dose.correctionCount === 1 ? "once" : `${dose.correctionCount} times`} since`}
        . An edit keeps the original.
      </p>
      <div className="sleep-entry-submit">
        <button className="button primary" type="submit" disabled={busy}>
          Save correction
        </button>
        <button className="button ghost" type="button" disabled={busy} onClick={onClose}>
          Cancel
        </button>
        <label className="check-row">
          <input
            type="checkbox"
            checked={draft.scheduled}
            disabled={busy}
            onChange={(event) => set({ scheduled: event.target.checked })}
          />
          It was a scheduled dose
        </label>
        <label className="check-row">
          <input
            type="checkbox"
            checked={draft.excluded}
            disabled={busy}
            onChange={(event) => set({ excluded: event.target.checked })}
          />
          Leave it out of reports
        </label>
        <button
          className="button ghost dose-delete"
          type="button"
          data-quiet
          disabled={busy}
          aria-label={`Delete ${dose.medicationLabel}, ${dose.civilTime}`}
          onClick={() => setErasing(true)}
        >
          Delete
        </button>
      </div>
    </form>
  );
}

// The dose history by day, one row to a dose, read a page at a time from the
// desktop and again after any change to medication data.
export function MedicationHistory({
  busy,
  tools,
  onCorrect,
  onDelete,
}: {
  busy: boolean;
  /** What can be done with all of it, on its heading's line. */
  tools?: ReactNode;
  onCorrect: (input: MedicationEventCorrectionInput) => Promise<void>;
  onDelete: (eventId: string) => Promise<void>;
}) {
  const [editing, setEditing] = useState("");
  const [requestedPage, setPage] = useState(0);
  const { data: history } = useLoaded(() => loadMedicationHistoryPage(requestedPage), {
    events: [medicationDataChangedEvent],
    key: requestedPage,
  });
  // The desktop says which page it read: one asked for past the end, as
  // after deleting the last page's only dose, comes back as the last.
  const events = history?.events ?? [];

  return (
    <section className="medication-history-section" aria-labelledby="medication-history-title">
      <div className="plan-section-head">
        <h2 id="medication-history-title">History</h2>
        {history && history.total > 0 && (
          <Pager
            noun="doses"
            total={history.total}
            page={history.page}
            pageSize={history.pageSize}
            shown={events.length}
            onPage={setPage}
          />
        )}
        {tools}
      </div>
      {!history ? (
        <Loading />
      ) : history.total === 0 ? (
        <p className="plan-empty">No doses recorded yet.</p>
      ) : (
        <ul className="dose-days">
          {byDay(events).map((day) => (
            <li key={day.date}>
              <h3>{dayName(day.date)}</h3>
              <ul>
                {day.events.map((item) => (
                  <li data-excluded={item.excluded || undefined} key={item.eventId}>
                    <div className="dose-line" title={item.civilTime}>
                      <span className="dose-time">{doseTime(item)}</span>
                      <strong>{item.medicationLabel}</strong>
                      <span>
                        {[
                          item.status === "skipped" && "skipped",
                          item.excluded && "left out of reports",
                          besideSleep(item),
                        ]
                          .filter(Boolean)
                          .join(", ")}
                        {item.note && <em>{item.note}</em>}
                      </span>
                      <span className="row-words">
                        <button
                          type="button"
                          data-quiet
                          disabled={busy}
                          aria-label={`Edit ${item.medicationLabel}, ${item.civilTime}`}
                          aria-expanded={editing === item.eventId}
                          onClick={() => setEditing(editing === item.eventId ? "" : item.eventId)}
                        >
                          Edit
                        </button>
                      </span>
                    </div>
                    {editing === item.eventId && (
                      <DoseEditor
                        dose={item}
                        busy={busy}
                        onCorrect={onCorrect}
                        onDelete={onDelete}
                        onClose={() => setEditing("")}
                      />
                    )}
                  </li>
                ))}
              </ul>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
