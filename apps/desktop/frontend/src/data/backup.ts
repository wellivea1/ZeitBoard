import { findWailsMethod, needsApp, unreadableAnswer, type WailsRoot } from "./wailsBridge";

// A backup in one file that a password opens, and putting one back. The app
// reads and writes it; the window is told its name, never where it lies.

/** Mirrors the app's own rule, so a short password is said before it is sent. */
export const minimumBackupPassword = 8;

export interface SavedBackup {
  fileName: string;
  size: string;
}

/** A backup someone chose or dropped, still closed. */
export interface BackupFile {
  token: string;
  fileName: string;
  /** Why it is none. */
  problem: string;
}

export interface Restored {
  /** ZeitBoard starts again with it. Otherwise there are records here it would replace. */
  ready: boolean;
  madeLabel: string;
  nights: number;
  here: number;
}

type UnknownRecord = Record<string, unknown>;

const isRecord = (value: unknown): value is UnknownRecord =>
  typeof value === "object" && value !== null;
const text = (value: unknown) => (typeof value === "string" ? value : "");
const count = (value: unknown) =>
  typeof value === "number" && Number.isInteger(value) && value >= 0 ? value : 0;

const app = () => globalThis as unknown as WailsRoot;

async function call<T>(
  name: string,
  read: (value: UnknownRecord) => T | undefined,
  input?: unknown,
): Promise<T> {
  const method = findWailsMethod(app(), [name]);
  if (!method) throw new Error(needsApp);
  const value = await method(input);
  const result = isRecord(value) ? read(value) : undefined;
  if (result === undefined) throw new Error(unreadableAnswer);
  return result;
}

const backupFile = (value: UnknownRecord): BackupFile | undefined =>
  text(value.fileName)
    ? { token: text(value.token), fileName: text(value.fileName), problem: text(value.problem) }
    : undefined;

/** Asks where to, and saves. Null when the dialog was closed. */
export const saveBackup = (password: string) =>
  call<SavedBackup | null>(
    "SaveBackup",
    (value) =>
      value.canceled === true
        ? null
        : text(value.fileName)
          ? { fileName: text(value.fileName), size: text(value.size) }
          : undefined,
    { password },
  );

/** Asks for a backup. Null when the dialog was closed. */
export const chooseBackup = () =>
  call<BackupFile | null>("ChooseBackup", (value) =>
    value.canceled === true ? null : backupFile(value),
  );

export const restoreBackup = (token: string, password: string, replace: boolean) =>
  call<Restored>(
    "RestoreBackup",
    (value) => ({
      ready: value.ready === true,
      madeLabel: text(value.madeLabel),
      nights: count(value.nights),
      here: count(value.here),
    }),
    { token, password, replace },
  );

/** The element a backup is dropped on; the app looks for this name. */
export const backupDropId = "backup-drop";

/** Hears of a backup dropped on the window. */
export function onBackupDropped(heard: (file: BackupFile) => void): () => void {
  const runtime = (globalThis as { runtime?: unknown }).runtime;
  if (!isRecord(runtime) || typeof runtime.EventsOn !== "function") return () => undefined;
  const stop = (runtime.EventsOn as (name: string, listener: (value: unknown) => void) => unknown)(
    "zeitboard:backup",
    (value) => {
      const file = isRecord(value) ? backupFile(value) : undefined;
      if (file) heard(file);
    },
  );
  return typeof stop === "function" ? (stop as () => void) : () => undefined;
}
