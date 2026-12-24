import { useEffect, useId, useState } from "react";
import {
  backupDropId,
  chooseBackup,
  onBackupDropped,
  restoreBackup,
  type BackupFile,
  type Restored,
} from "../data/backup";

const nights = (count: number) =>
  `${new Intl.NumberFormat("en-US").format(count)} ${count === 1 ? "night" : "nights"}`;
const failed = (reason: unknown) =>
  reason instanceof Error ? reason.message : "That did not finish. Try again.";

/** Putting back a backup: the file, its password, and a word before anything goes. */
export function RestoreBackup() {
  const id = useId();
  const [file, setFile] = useState<BackupFile>();
  const [password, setPassword] = useState("");
  const [found, setFound] = useState<Restored>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const take = (chosen: BackupFile) => {
    setPassword("");
    setFound(undefined);
    setError(chosen.problem && `${chosen.fileName}: ${chosen.problem}`);
    setFile(chosen.problem ? undefined : chosen);
  };
  useEffect(() => onBackupDropped(take), []);

  const choose = () =>
    void chooseBackup().then(
      (chosen) => chosen && take(chosen),
      (reason: unknown) => setError(failed(reason)),
    );
  const restore = (replace: boolean) => {
    if (!file) return;
    setBusy(true);
    setError("");
    void restoreBackup(file.token, password, replace).then(
      (result) => {
        setFound(result);
        // Once it is ready the window goes, and comes back with the backup.
        setBusy(result.ready);
      },
      (reason: unknown) => {
        setBusy(false);
        setError(failed(reason));
      },
    );
  };

  if (found?.ready) {
    return (
      <p className="connect-done" role="status">
        ZeitBoard opens again with {nights(found.nights)} from {found.madeLabel}.
      </p>
    );
  }
  if (!file) {
    return (
      <>
        <div className="file-drop" id={backupDropId} data-file-drop-target="">
          <p>Drop the backup here</p>
          <button className="button secondary" type="button" onClick={choose}>
            Choose a file
          </button>
        </div>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
      </>
    );
  }
  const another = (
    <span className="row-words">
      <button type="button" data-quiet disabled={busy} onClick={() => setFile(undefined)}>
        Choose another file
      </button>
    </span>
  );
  if (found) {
    return (
      <div className="restore-backup" role="group" aria-label="Replace what is here">
        <p>
          {nights(found.here)} {found.here === 1 ? "is" : "are"} here already. The backup of{" "}
          {found.madeLabel} has {nights(found.nights)}, and takes the place of everything on this
          computer.
        </p>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        <div className="file-found-end">
          <button
            className="button primary"
            type="button"
            disabled={busy}
            onClick={() => restore(true)}
          >
            {busy ? "Putting it back…" : "Replace what is here"}
          </button>
          {another}
        </div>
      </div>
    );
  }
  return (
    <form
      className="restore-backup"
      aria-label={`The password of ${file.fileName}`}
      onSubmit={(event) => {
        event.preventDefault();
        if (password && !busy) restore(false);
      }}
    >
      <p>{file.fileName}</p>
      <div className="file-choice">
        <label htmlFor={`${id}-password`}>The password you gave it</label>
        <input
          id={`${id}-password`}
          type="password"
          autoComplete="off"
          autoFocus
          value={password}
          disabled={busy}
          onChange={(event) => setPassword(event.target.value)}
        />
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <div className="file-found-end">
        <button className="button primary" type="submit" disabled={busy || !password}>
          {busy ? "Opening it…" : "Put it back"}
        </button>
        {another}
      </div>
    </form>
  );
}
