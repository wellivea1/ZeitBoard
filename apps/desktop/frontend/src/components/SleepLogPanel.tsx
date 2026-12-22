import { SleepEntryForm } from "./SleepEntryForm";
import { useEffect, useRef, useState } from "react";
import { Loading } from "./Loading";
import { QuickLogBar } from "./QuickLogBar";
import { useLoaded } from "../state/useLoaded";
import { deleteWord } from "../data/deletion";
import { SleepNightRow } from "./SleepNightRow";
import { notifySleepDataChanged, sleepDataChangedEvent } from "../data/sleepDataEvents";
import {
  addSleepEntry,
  correctSleepEntry,
  deleteSleepObservation,
  loadSleepLogPage,
  sleepLogUnavailable,
  suppressSleepEntry,
  undoSleepCorrection,
  type SleepCorrectionInput,
  type SleepEntry,
  type SleepLogPage,
} from "../data/sleepEntries";
import { hasDesktopBridge } from "../data/wailsBridge";
import { civilMinute, localZone } from "../utils/civilTime";
import { correctionForm, sleepFormInput, type SleepForm } from "../utils/sleepForm";

/** The last eight hours, ending now, in this computer's zone. */
function initialSleepForm(): SleepForm {
  const end = new Date();
  end.setSeconds(0, 0);
  const start = new Date(end.getTime() - 8 * 60 * 60 * 1000);
  const zoneId = localZone();
  return {
    start: { wall: civilMinute(start.getTime(), zoneId) },
    end: { wall: civilMinute(end.getTime(), zoneId) },
    zoneId,
    classification: "principal",
  };
}

const noEntries: SleepLogPage = {
  status: "empty",
  empty: true,
  message: "",
  entries: [],
  total: 0,
  page: 0,
  pageSize: 0,
};

/** Log › Sleep with "Add a past night" already open. */
const addNightHash = "#/log/sleep/add";

// The sleep log: entry, correction history, suppression and erasure.
//
// It moved out of Data Sources in slice U-H. Recording last night is not the
// same job as configuring where records come from, and the two were sharing a
// 593-line screen because they had both grown there. Data Sources keeps the
// sources; this is the log.
export function SleepLogPanel() {
  const [entryPage, setEntryPage] = useState(0);
  const { data: loadedEntries } = useLoaded(() => loadSleepLogPage(entryPage), {
    events: [sleepDataChangedEvent],
    fallback: sleepLogUnavailable,
    key: entryPage,
  });
  const entriesData = loadedEntries ?? noEntries;
  const [form, setForm] = useState<SleepForm>(initialSleepForm);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingSnapshot, setEditingSnapshot] = useState<SleepEntry | null>(null);
  const [editExcluded, setEditExcluded] = useState(false);
  const [editForm, setEditForm] = useState<SleepForm>(initialSleepForm);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // Each form says why it was not saved beside itself; a night's other
  // actions say it above the log. One line for all three once put a failed
  // correction's message under the form for adding a night, out of view.
  const [addError, setAddError] = useState("");
  const [editError, setEditError] = useState("");
  const [formError, setFormError] = useState("");
  const [statusMessage, setStatusMessage] = useState("");

  const addRef = useRef<HTMLDetailsElement>(null);

  // "Add a past night" elsewhere (Home, before a forecast) arrives here with
  // the form open and its first field ready.
  useEffect(() => {
    const openFromAddress = () => {
      const fold = addRef.current;
      if (window.location.hash !== addNightHash || !fold) return;
      fold.open = true;
      fold.querySelector<HTMLElement>("input, select, textarea")?.focus();
    };
    openFromAddress();
    window.addEventListener("hashchange", openFromAddress);
    return () => window.removeEventListener("hashchange", openFromAddress);
  }, []);

  const submitEntry = async () => {
    const ready = sleepFormInput(form);
    setStatusMessage("");
    setAddError("problem" in ready ? ready.problem : "");
    if ("problem" in ready) return;
    setBusy(true);
    try {
      await addSleepEntry(ready.input);
      notifySleepDataChanged();
      setStatusMessage("Night saved.");
      setForm(initialSleepForm());
    } catch (error) {
      setAddError(error instanceof Error ? error.message : "The night could not be saved.");
    } finally {
      setBusy(false);
    }
  };

  const beginEdit = (entry: SleepEntry) => {
    setEditingSnapshot(entry);
    setEditExcluded(entry.suppressed);
    setEditingId(entry.observationId);
    setDeletingId(null);
    setEditForm(correctionForm(entry));
    setEditError("");
    setFormError("");
  };

  const saveEdit = async () => {
    if (!editingId || !editingSnapshot) return;
    const ready = sleepFormInput(editForm);
    setStatusMessage("");
    setEditError("problem" in ready ? ready.problem : "");
    if ("problem" in ready) return;
    setBusy(true);
    try {
      const correction: SleepCorrectionInput = {
        observationId: editingId,
        reviewToken: editingSnapshot.reviewToken,
        excluded: editExcluded,
        ...ready.input,
      };
      await correctSleepEntry(correction);
      notifySleepDataChanged();
      setStatusMessage("Correction saved. The original stays in its history.");
      setEditingId(null);
    } catch (error) {
      setEditError(error instanceof Error ? error.message : "The correction could not be saved.");
    } finally {
      setBusy(false);
    }
  };

  const undoEdit = async (entry: SleepEntry) => {
    setBusy(true);
    setFormError("");
    setDeletingId(null);
    try {
      await undoSleepCorrection(entry.observationId, entry.reviewToken);
      notifySleepDataChanged();
      setStatusMessage("Edit undone. It stays in the night's history.");
    } catch (error) {
      setFormError(error instanceof Error ? error.message : "The edit could not be undone.");
    } finally {
      setBusy(false);
    }
  };

  const suppressEntry = async (entry: SleepEntry) => {
    setBusy(true);
    setFormError("");
    setDeletingId(null);
    try {
      await suppressSleepEntry(entry.observationId, entry.reviewToken);
      notifySleepDataChanged();
      setStatusMessage("Night left out of the forecast.");
    } catch (error) {
      setFormError(error instanceof Error ? error.message : "The night could not be left out.");
    } finally {
      setBusy(false);
    }
  };

  const beginDelete = (entry: SleepEntry) => {
    setDeletingId(entry.observationId);
    setEditingId(null);
    setFormError("");
  };

  const deleteEntry = async (entry: SleepEntry) => {
    setBusy(true);
    setFormError("");
    try {
      await deleteSleepObservation(entry.observationId, deleteWord);
      notifySleepDataChanged();
      setStatusMessage("Night deleted.");
      setDeletingId(null);
    } catch (error) {
      setFormError(error instanceof Error ? error.message : "The night could not be deleted.");
    } finally {
      setBusy(false);
    }
  };

  // The desktop says which page it read: one asked for past the end, as
  // after deleting the last page's only night, comes back as the last.
  const { page, pageSize, total } = entriesData;
  const entryPageCount = pageSize > 0 ? Math.max(1, Math.ceil(total / pageSize)) : 1;
  const entryStart = page * pageSize;

  return (
    <section className="sleep-log-workspace" aria-label="Sleep log">
      {/* Recording the night that just happened is two taps; a form for it
          is for nights that were missed. */}
      <QuickLogBar />
      <details className="sleep-add fold" ref={addRef}>
        <summary>Add a past night</summary>
        <form
          aria-label="Add a night"
          onSubmit={(event) => {
            event.preventDefault();
            void submitEntry();
          }}
        >
          <SleepEntryForm
            form={form}
            onChange={setForm}
            submitLabel="Save night"
            disabled={busy || entriesData.status === "unavailable"}
            error={addError}
          />
        </form>
      </details>
      {formError && (
        <p className="form-error" role="alert">
          {formError}
        </p>
      )}
      <p className="form-status" role="status" aria-live="polite">
        {statusMessage}
      </p>

      <section className="sleep-entry-list-panel" aria-labelledby="sleep-log-title">
        <div className="plan-section-head">
          <h2 id="sleep-log-title">
            Sleep log
            {total > 0 && <span className="count">{total}</span>}
          </h2>
          <small>Edits keep the original. Delete removes a night for good.</small>
        </div>
        {loadedEntries === undefined ? (
          <Loading />
        ) : entriesData.status === "unavailable" ? (
          <div className="sleep-log-empty">
            {/* The browser preview has no log to fail to read. */}
            <h2>
              {hasDesktopBridge()
                ? "The sleep log could not be read"
                : "The sleep log opens in the ZeitBoard app"}
            </h2>
            <p>{entriesData.message} Nothing saved has changed.</p>
          </div>
        ) : total === 0 ? (
          <div className="sleep-log-empty">
            <h2>No sleep recorded yet</h2>
            <p>
              Use the buttons above when you go to sleep and wake up, or{" "}
              <button
                className="text-link"
                type="button"
                onClick={() => {
                  if (addRef.current) addRef.current.open = true;
                }}
              >
                add a past night
              </button>
              . Forecasts start once there are enough nights.
            </p>
          </div>
        ) : (
          <>
            {entryPageCount > 1 && (
              <nav className="sleep-log-pagination" aria-label="Sleep log pages">
                <span>
                  Nights {entryStart + 1}-{entryStart + entriesData.entries.length} of {total}
                </span>
                <button
                  className="button secondary compact"
                  type="button"
                  disabled={page === 0}
                  onClick={() => setEntryPage(Math.max(0, page - 1))}
                >
                  Newer nights
                </button>
                <button
                  className="button secondary compact"
                  type="button"
                  disabled={page >= entryPageCount - 1}
                  onClick={() => setEntryPage(Math.min(entryPageCount - 1, page + 1))}
                >
                  Older nights
                </button>
              </nav>
            )}
            <ul className="sleep-night-list">
              {entriesData.entries.map((entry) => (
                <SleepNightRow
                  key={entry.observationId}
                  entry={entry}
                  editing={editingId === entry.observationId}
                  editForm={editForm}
                  editError={editError}
                  busy={busy}
                  deleteConfirming={deletingId === entry.observationId}
                  onBeginEdit={() => beginEdit(entry)}
                  onCancelEdit={() => setEditingId(null)}
                  onEditChange={setEditForm}
                  onSaveEdit={saveEdit}
                  editExcluded={editExcluded}
                  onEditExcluded={setEditExcluded}
                  onUndo={() => void undoEdit(entry)}
                  onSuppress={() => void suppressEntry(entry)}
                  onBeginDelete={() => beginDelete(entry)}
                  onCancelDelete={() => setDeletingId(null)}
                  onDelete={() => void deleteEntry(entry)}
                />
              ))}
            </ul>
          </>
        )}
      </section>
    </section>
  );
}
