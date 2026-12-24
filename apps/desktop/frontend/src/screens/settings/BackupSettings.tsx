import { useState } from "react";
import { RestoreBackup } from "../../components/RestoreBackup";
import { minimumBackupPassword, saveBackup } from "../../data/backup";
import { SettingRow, SettingsGroup } from "./SettingRow";

/** The password a new backup gets, typed twice. */
function SaveForm({ onSaved, onClose }: { onSaved: (words: string) => void; onClose: () => void }) {
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const short = [...password].length < minimumBackupPassword;

  const save = () => {
    if (short) {
      setError(`Choose a password of at least ${minimumBackupPassword} characters.`);
      return;
    }
    if (password !== again) {
      setError("The two passwords are not the same.");
      return;
    }
    setBusy(true);
    setError("");
    void saveBackup(password).then(
      (saved) => {
        setBusy(false);
        if (saved) onSaved(`Saved as ${saved.fileName}, ${saved.size}.`);
      },
      (reason: unknown) => {
        setBusy(false);
        setError(reason instanceof Error ? reason.message : "The backup could not be saved.");
      },
    );
  };

  return (
    <form
      className="setting-open"
      aria-label="Save a backup"
      onSubmit={(event) => {
        event.preventDefault();
        if (!busy) save();
      }}
    >
      <SettingRow
        title="Its password"
        about="Nobody can open the backup without it, so keep it somewhere safe"
        field={(props) => (
          <input
            {...props}
            type="password"
            autoComplete="new-password"
            autoFocus
            value={password}
            disabled={busy}
            onChange={(event) => setPassword(event.target.value)}
          />
        )}
      />
      <SettingRow
        title="The same again"
        field={(props) => (
          <input
            {...props}
            type="password"
            autoComplete="new-password"
            value={again}
            disabled={busy}
            onChange={(event) => setAgain(event.target.value)}
          />
        )}
      />
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <p className="setting-open-actions">
        <button className="button primary" type="submit" disabled={busy || !password || !again}>
          {busy ? "Saving…" : "Choose where, and save"}
        </button>
        <button className="button ghost" type="button" disabled={busy} onClick={onClose}>
          Cancel
        </button>
      </p>
    </form>
  );
}

/** Everything in one file, and back again. */
export function BackupSettings() {
  const [open, setOpen] = useState<"save" | "restore" | null>(null);
  const [message, setMessage] = useState("");
  const toggle = (part: "save" | "restore") => {
    setMessage("");
    setOpen(open === part ? null : part);
  };
  return (
    <SettingsGroup title="Backup">
      <SettingRow
        title="Save a backup"
        about="Everything you have recorded and chosen, in one file. Your phone and ChatGPT are not in it."
      >
        <button
          className="button secondary compact"
          type="button"
          aria-expanded={open === "save"}
          onClick={() => toggle("save")}
        >
          {open === "save" ? "Close" : "Save"}
        </button>
      </SettingRow>
      {open === "save" && (
        <SaveForm
          onSaved={(words) => {
            setOpen(null);
            setMessage(words);
          }}
          onClose={() => setOpen(null)}
        />
      )}
      <SettingRow title="Put back a backup" about="Takes the place of everything on this computer">
        <span className="row-words">
          <button
            type="button"
            data-quiet
            aria-expanded={open === "restore"}
            onClick={() => toggle("restore")}
          >
            {open === "restore" ? "Close" : "Put back"}
          </button>
        </span>
      </SettingRow>
      {open === "restore" && (
        <div className="setting-more">
          <RestoreBackup />
        </div>
      )}
      <p className="form-status" role="status" aria-live="polite">
        {message}
      </p>
    </SettingsGroup>
  );
}
