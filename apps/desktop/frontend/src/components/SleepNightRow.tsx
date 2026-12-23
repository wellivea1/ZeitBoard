import { useId, useState } from "react";
import { SleepEntryForm } from "./SleepEntryForm";
import type { SleepEntry } from "../data/sleepEntries";
import type { SleepForm } from "../utils/sleepForm";
import { ConfirmDelete } from "./ConfirmDelete";
import { NightBar } from "./NightBar";
import { nightWording, shortLength, sourceWording } from "../utils/sleepWording";

// One night in the sleep log, on one row: when, how long, and where that falls
// on the clock. Editing is one press; where it came from, what was changed, and
// the rarer actions open under it.

const correctionHistoryPerPage = 50;

function isCorrected(entry: SleepEntry): boolean {
  return (
    entry.startLocal !== entry.effectiveStartLocal ||
    entry.endLocal !== entry.effectiveEndLocal ||
    entry.classification !== entry.effectiveClassification
  );
}

/**
 * What sets a night apart from an ordinary one. A night its source deleted is
 * kept, and left out unless a correction of the owner's stands on it (ADR-0072).
 */
function nightState(entry: SleepEntry): string {
  if (entry.needsReview) return "needs review";
  if (entry.removedAtSource && entry.suppressed) return "gone from Health Connect";
  if (entry.suppressed) return "left out";
  return isCorrected(entry) ? "corrected" : "";
}

const kindWords: Record<SleepEntry["effectiveClassification"], string> = {
  principal: "",
  nap: "nap",
  unknown: "night or nap not said",
};

/** Why a night its source deleted is left out, or why it still counts. */
function RemovedNote({ entry }: { entry: SleepEntry }) {
  if (!entry.removedAtSource || entry.needsReview) return null;
  return (
    <p className="sleep-night-note">
      {entry.suppressed
        ? "Health Connect no longer has this night, so the forecast leaves it out. Edit it to count it again."
        : "Health Connect no longer has this night. It still counts, because your correction stands."}
    </p>
  );
}

/** Every change made to a night, read a page at a time and only once asked for. */
function CorrectionHistory({ entry }: { entry: SleepEntry }) {
  const [historyPage, setHistoryPage] = useState(0);
  const [historyOpen, setHistoryOpen] = useState(false);
  if (entry.history.length === 0) return null;
  const historyPageCount = Math.max(1, Math.ceil(entry.history.length / correctionHistoryPerPage));
  const safeHistoryPage = Math.min(historyPage, historyPageCount - 1);
  const historyStart = safeHistoryPage * correctionHistoryPerPage;
  const visibleHistory = entry.history.slice(historyStart, historyStart + correctionHistoryPerPage);
  return (
    <details
      className="sleep-entry-history fold"
      onToggle={(event) => setHistoryOpen(event.currentTarget.open)}
    >
      <summary>Correction history ({entry.history.length})</summary>
      {historyOpen && (
        <>
          <ul>
            {visibleHistory.map((item) => (
              <li key={item.correctionId}>
                <strong>{item.createdLabel}</strong> {item.summary}
              </li>
            ))}
          </ul>
          {historyPageCount > 1 && (
            <nav className="sleep-history-pagination" aria-label="Correction history pages">
              <span>
                Corrections {historyStart + 1}-
                {Math.min(historyStart + correctionHistoryPerPage, entry.history.length)} of{" "}
                {entry.history.length}
              </span>
              <button
                className="button secondary compact"
                type="button"
                disabled={safeHistoryPage === 0}
                onClick={() => setHistoryPage((page) => Math.max(0, page - 1))}
              >
                Previous corrections
              </button>
              <button
                className="button secondary compact"
                type="button"
                disabled={safeHistoryPage === historyPageCount - 1}
                onClick={() => setHistoryPage((page) => Math.min(historyPageCount - 1, page + 1))}
              >
                Next corrections
              </button>
            </nav>
          )}
        </>
      )}
    </details>
  );
}

export function SleepNightRow({
  entry,
  editing,
  editForm,
  editError,
  busy,
  deleteConfirming,
  onBeginEdit,
  onCancelEdit,
  onEditChange,
  onSaveEdit,
  editExcluded,
  onEditExcluded,
  onUndo,
  onSuppress,
  onBeginDelete,
  onCancelDelete,
  onDelete,
}: {
  entry: SleepEntry;
  editing: boolean;
  editForm: SleepForm;
  /** Why the correction was not saved. */
  editError: string;
  busy: boolean;
  deleteConfirming: boolean;
  onBeginEdit: () => void;
  onCancelEdit: () => void;
  onEditChange: (form: SleepForm) => void;
  onSaveEdit: () => void;
  editExcluded: boolean;
  onEditExcluded: (value: boolean) => void;
  onUndo: () => void;
  onSuppress: () => void;
  onBeginDelete: () => void;
  onCancelDelete: () => void;
  onDelete: () => void;
}) {
  const [more, setMore] = useState(false);
  const moreId = useId();
  const night = nightWording({
    startLocal: entry.effectiveStartLocal,
    endLocal: entry.effectiveEndLocal,
    startLabel: entry.effectiveStartLabel,
    endLabel: entry.effectiveEndLabel,
  });
  const name = `${night.day}, ${night.time}`;
  const about = [
    shortLength(entry.durationLabel),
    kindWords[entry.effectiveClassification],
    nightState(entry),
  ].filter(Boolean);

  return (
    <li
      className="sleep-night"
      data-suppressed={entry.suppressed || undefined}
      data-review={entry.needsReview || undefined}
    >
      <div
        className="sleep-night-line"
        title={`${entry.effectiveStartLabel} to ${entry.effectiveEndLabel}`}
      >
        <strong>{night.day}</strong>
        <span className="sleep-night-time">{night.time}</span>
        <span>{about.join(", ")}</span>
        <NightBar startLocal={entry.effectiveStartLocal} endLocal={entry.effectiveEndLocal} />
        <span className="row-words">
          <button
            type="button"
            data-quiet
            aria-label={`Edit ${name}`}
            aria-expanded={editing}
            onClick={editing ? onCancelEdit : onBeginEdit}
            disabled={busy}
          >
            Edit
          </button>
          <button
            type="button"
            data-quiet
            className="row-more"
            aria-label={`More about ${name}`}
            aria-expanded={more}
            aria-controls={more ? moreId : undefined}
            onClick={() => setMore(!more)}
          >
            ⋯
          </button>
        </span>
      </div>

      {more && (
        <div className="sleep-night-more" id={moreId}>
          <p>
            {[
              sourceWording(entry.provenanceLabel),
              entry.recordedAway,
              isCorrected(entry) && `First recorded ${entry.startLabel} to ${entry.endLabel}`,
            ]
              .filter(Boolean)
              .join(". ")}
            .
          </p>
          <span className="row-words">
            {entry.canUndo && (
              <button
                type="button"
                aria-label={`Undo the last edit to ${name}`}
                onClick={onUndo}
                disabled={busy}
              >
                Undo the last edit
              </button>
            )}
            {!entry.suppressed && (
              <button
                type="button"
                aria-label={`Leave ${name} out of the forecast`}
                onClick={onSuppress}
                disabled={entry.needsReview || busy}
              >
                Leave out of the forecast
              </button>
            )}
            <button
              type="button"
              aria-label={`Delete ${name}`}
              onClick={onBeginDelete}
              disabled={busy}
            >
              Delete
            </button>
          </span>
          <CorrectionHistory entry={entry} />
        </div>
      )}

      <RemovedNote entry={entry} />

      {entry.needsReview && (
        <div role="status" className="sleep-night-review">
          <p>
            Your edits and the recorded times disagree, so forecasts are paused. Editing starts from
            the recorded times: {entry.sourceWindowLabel}.
          </p>
          <ul>
            {entry.activeEdits.map((edit) => (
              <li key={edit.correctionId}>
                {edit.createdLabel}: {edit.summary}
              </li>
            ))}
          </ul>
          <p>Enter the times that are right and save to settle it.</p>
        </div>
      )}

      {editing && (
        <form
          className="sleep-edit-form"
          onSubmit={(event) => {
            event.preventDefault();
            onSaveEdit();
          }}
        >
          <SleepEntryForm
            form={editForm}
            onChange={onEditChange}
            submitLabel="Save correction"
            disabled={busy}
            editing
            excluded={editExcluded}
            onExcludedChange={onEditExcluded}
            onCancel={onCancelEdit}
            error={editError}
          />
        </form>
      )}

      {deleteConfirming && (
        <ConfirmDelete
          question="Delete this night for good?"
          action="Delete night"
          busy={busy}
          onConfirm={onDelete}
          onCancel={onCancelDelete}
        >
          <p>
            This deletes it and its corrections. To keep it, leave it out of the forecast instead.
          </p>
        </ConfirmDelete>
      )}
    </li>
  );
}
