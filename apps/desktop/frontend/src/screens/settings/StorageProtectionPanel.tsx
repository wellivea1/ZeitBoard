import { useState } from "react";
import { Loading } from "../../components/Loading";
import {
  loadStorageProtection,
  setStorageEncryption,
  type StorageEncryption,
  type StorageProtectionFile,
} from "../../data/storageProtection";
import { useLoaded } from "../../state/useLoaded";
import { SettingRow, SettingsGroup } from "./SettingRow";

// Beside export and deletion, so the answer to "who else can read this" is
// where someone is already thinking about it.

function fileNote(file: StorageProtectionFile) {
  const access = file.note ?? "restricted to your account";
  return file.encrypted ? `${access}, encrypted by Windows` : access;
}

function encryptionState(encryption: StorageEncryption) {
  if (encryption.pending) {
    return encryption.chosen
      ? "Windows encrypts the files when ZeitBoard next starts. Quit it from its icon beside the clock, and open it again."
      : "Windows decrypts the files when ZeitBoard next starts.";
  }
  if (encryption.files > 0 && encryption.encryptedFiles === encryption.files) {
    return `Windows encrypts all ${encryption.files} files.`;
  }
  return "Not encrypted.";
}

// Where ZeitBoard cannot encrypt its files itself, the system's own disk
// encryption is the way, named as each system names it.
function noEncryptionCopy(platform: string) {
  switch (platform) {
    case "windows":
      return "This edition of Windows cannot encrypt files; that comes with Pro, Enterprise and Education. Device encryption or BitLocker, in Windows Settings, encrypts the whole disk instead.";
    case "macos":
      return "ZeitBoard encrypts its files only on Windows. On a Mac, FileVault, in System Settings › Privacy & Security, encrypts the whole disk, and these files with it.";
    default:
      return "ZeitBoard encrypts its files only on Windows. Here, encrypting the whole disk, which most systems offer when they are installed, protects these files with everything else.";
  }
}

// Windows' file encryption (ADR-0063). What it protects, what it does not, and
// how the files could be lost are said before the choice is made.
function EncryptionRow({
  encryption,
  onChoose,
  busy,
}: {
  encryption: StorageEncryption;
  onChoose: (encrypt: boolean) => void;
  busy: boolean;
}) {
  if (!encryption.supported) {
    return (
      <SettingRow
        title={encryption.platform === "windows" ? "Encrypted by Windows" : "Encryption"}
        about={noEncryptionCopy(encryption.platform)}
      />
    );
  }
  return (
    <SettingRow
      title="Encrypted by Windows"
      about={
        <>
          <span role="status">{encryptionState(encryption)}</span> Windows uses a key kept in your
          Windows account, and offers to back it up. Keep that backup away from this computer:
          without it, losing this account or having its password reset leaves the files unreadable.
        </>
      }
    >
      <button
        type="button"
        className="button secondary compact"
        disabled={busy}
        onClick={() => onChoose(!encryption.chosen)}
      >
        {encryption.chosen ? "Stop encrypting" : "Encrypt with Windows"}
      </button>
    </SettingRow>
  );
}

export function StorageProtectionPanel() {
  const loaded = useLoaded(loadStorageProtection);
  const report = loaded.data;
  const exposed = (report?.files ?? []).filter((file) => !file.ownerOnly || file.inherited);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const choose = (encrypt: boolean) => {
    setBusy(true);
    setError("");
    void setStorageEncryption(encrypt).then(
      (next) => {
        loaded.set(next);
        setBusy(false);
      },
      (reason: unknown) => {
        setError(reason instanceof Error ? reason.message : "The choice could not be saved.");
        setBusy(false);
      },
    );
  };

  const problem = error || report?.encryption.problem;
  return (
    <SettingsGroup title="ZeitBoard's files">
      {report === undefined ? (
        <Loading>Checking file permissions…</Loading>
      ) : (
        <SettingRow
          title="Who can read them"
          about={
            <>
              <strong
                data-state={report.state}
                role={report.state === "at_risk" ? "alert" : undefined}
              >
                {report.headline}
              </strong>{" "}
              {/* Never let a file permission read as encryption. */}
              {report.detail}
            </>
          }
        />
      )}
      {/* The headline speaks for the files that are as they should be. */}
      {exposed.length > 0 && (
        <ul className="setting-more storage-exposed">
          {exposed.map((file) => (
            <li key={file.name}>
              <span>{file.name}</span>
              <small>{fileNote(file)}</small>
            </li>
          ))}
        </ul>
      )}
      {report && report.state !== "unknown" && (
        <EncryptionRow encryption={report.encryption} onChoose={choose} busy={busy} />
      )}
      {problem && (
        <p className="form-error" role="alert">
          {problem}
        </p>
      )}
    </SettingsGroup>
  );
}
