import { useState } from "react";
import { ConfirmDelete } from "../../components/ConfirmDelete";
import { removeZeitBoard } from "../../data/updates";
import { SettingRow, SettingSwitch } from "./SettingRow";

/**
 * Takes ZeitBoard off this computer, on a system whose list of apps does not
 * hold it. The records stay, unless their deletion is confirmed like any other.
 */
export function RemoveZeitBoard() {
  const [open, setOpen] = useState(false);
  const [records, setRecords] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const remove = () => {
    setBusy(true);
    setError("");
    // ZeitBoard closes when it worked, and the window with it.
    removeZeitBoard(records).catch((reason: unknown) => {
      setBusy(false);
      setError(reason instanceof Error ? reason.message : "That did not finish. Try again.");
    });
  };
  const close = () => {
    setOpen(false);
    setRecords(false);
  };
  return (
    <>
      <SettingRow title="Remove ZeitBoard" about="From your applications and this computer">
        {!open && (
          <button className="button secondary compact" type="button" onClick={() => setOpen(true)}>
            Remove
          </button>
        )}
      </SettingRow>
      {open && (
        <div className="setting-open">
          <SettingSwitch
            title="Delete everything I have recorded as well"
            about={
              records
                ? "Your phone keeps what it has"
                : "Otherwise it stays, and is there again if you add ZeitBoard later"
            }
            checked={records}
            disabled={busy}
            onChange={setRecords}
          />
          {records ? (
            <ConfirmDelete
              question="Remove ZeitBoard and delete everything?"
              action="Remove and delete"
              busyAction="Removing…"
              busy={busy}
              onConfirm={remove}
              onCancel={close}
            >
              <p>
                Every night, dose, task, calendar and setting on this computer goes. This cannot be
                undone.
              </p>
            </ConfirmDelete>
          ) : (
            <p className="setting-open-actions">
              <button className="button primary" type="button" disabled={busy} onClick={remove}>
                {busy ? "Removing…" : "Remove ZeitBoard"}
              </button>
              <button
                className="button ghost"
                data-quiet
                type="button"
                disabled={busy}
                onClick={close}
              >
                Cancel
              </button>
            </p>
          )}
        </div>
      )}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </>
  );
}
