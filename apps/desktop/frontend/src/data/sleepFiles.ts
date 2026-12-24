import { findWailsMethod, needsApp, unreadableAnswer, type WailsRoot } from "./wailsBridge";

// Nights from files people already have. The app reads the file; the window is
// told what is in it, and never where it lies.

export interface SleepPlace {
  zone: string;
  /** The first and the last day there, as 2026-03-05. */
  from: string;
  through: string;
}

/** How to read the file: where the nights were, and which columns hold them. */
export interface SleepFileChoices {
  zone: string;
  places: SleepPlace[];
  start: string;
  end: string;
  dates: string;
  day: string;
}

export interface SleepOption {
  id: string;
  label: string;
}

/** A table's first lines, how ZeitBoard reads them, and how else it could. */
export interface SleepTable {
  lines: number;
  header: string[];
  first: { cells: string[]; reads: string; unread: boolean }[];
  starts: SleepOption[];
  ends: SleepOption[];
  /** Asked only where the table leaves it open. */
  dates: SleepOption[];
  days: SleepOption[];
  start: string;
  end: string;
  order: string;
  day: string;
}

export interface SleepFile {
  token: string;
  fileName: string;
  layout: "fitbit" | "google" | "zeitboard" | "table";
  firstLabel: string;
  lastLabel: string;
  nights: number;
  naps: number;
  here: number;
  new: number;
  needsZone: boolean;
  zone: string;
  table?: SleepTable;
  unread: { where: string; why: string }[];
  unreadCount: number;
}

/** A file whose nights are here. */
export interface SleepImport {
  id: string;
  fileName: string;
  atLabel: string;
  sleeps: number;
}

type UnknownRecord = Record<string, unknown>;

const isRecord = (value: unknown): value is UnknownRecord =>
  typeof value === "object" && value !== null && !Array.isArray(value);
const text = (value: unknown) => (typeof value === "string" ? value : "");
const count = (value: unknown) =>
  typeof value === "number" && Number.isInteger(value) && value >= 0 ? value : 0;
const list = (value: unknown): unknown[] => (Array.isArray(value) ? value : []);
const options = (value: unknown): SleepOption[] =>
  list(value).flatMap((item) =>
    isRecord(item) && text(item.id) && text(item.label)
      ? [{ id: text(item.id), label: text(item.label) }]
      : [],
  );

function tableOf(value: unknown): SleepTable | undefined {
  if (!isRecord(value)) return undefined;
  const table: SleepTable = {
    lines: count(value.lines),
    header: list(value.header).map(text),
    first: list(value.first).flatMap((line) =>
      isRecord(line)
        ? [
            {
              cells: list(line.cells).map(text),
              reads: text(line.reads),
              unread: line.unread === true,
            },
          ]
        : [],
    ),
    starts: options(value.starts),
    ends: options(value.ends),
    dates: options(value.dates),
    days: options(value.days),
    start: text(value.start),
    end: text(value.end),
    order: text(value.order),
    day: text(value.day),
  };
  return table.starts.length > 0 && table.ends.length > 0 ? table : undefined;
}

export function normalizeSleepFile(value: unknown): SleepFile | undefined {
  if (!isRecord(value) || !text(value.token)) return undefined;
  const layout = value.layout;
  if (layout !== "fitbit" && layout !== "google" && layout !== "zeitboard" && layout !== "table") {
    return undefined;
  }
  const table = tableOf(value.table);
  if (layout === "table" && !table) return undefined;
  return {
    token: text(value.token),
    fileName: text(value.fileName),
    layout,
    firstLabel: text(value.firstLabel),
    lastLabel: text(value.lastLabel),
    nights: count(value.nights),
    naps: count(value.naps),
    here: count(value.here),
    new: count(value.new),
    needsZone: value.needsZone === true,
    zone: text(value.zone),
    ...(table ? { table } : {}),
    unread: list(value.unread).flatMap((item) =>
      isRecord(item) ? [{ where: text(item.where), why: text(item.why) }] : [],
    ),
    unreadCount: count(value.unreadCount),
  };
}

function normalizeSleepImport(value: unknown): SleepImport | undefined {
  if (!isRecord(value) || !text(value.id)) return undefined;
  return {
    id: text(value.id),
    fileName: text(value.fileName),
    atLabel: text(value.atLabel),
    sleeps: count(value.sleeps),
  };
}

const app = () => globalThis as unknown as WailsRoot;

async function call<T>(
  name: string,
  read: (value: unknown) => T | undefined,
  input?: unknown,
): Promise<T> {
  const method = findWailsMethod(app(), [name]);
  if (!method) throw new Error(needsApp);
  const result = read(await method(input));
  if (result === undefined) throw new Error(unreadableAnswer);
  return result;
}

/** Whether there is an app here to read files. */
export const hasSleepFiles = () => findWailsMethod(app(), ["ChooseSleepFile"]) !== undefined;

/** Asks for a file. Null when the dialog was closed. */
export const chooseSleepFile = () =>
  call<SleepFile | null>("ChooseSleepFile", (value) =>
    isRecord(value) && value.canceled === true ? null : normalizeSleepFile(value),
  );

/** Reads the same file another way. */
export const readSleepFile = (token: string, choices: SleepFileChoices) =>
  call("ReadSleepFile", normalizeSleepFile, { token, ...choices });

export const bringInSleepFile = (token: string, choices: SleepFileChoices) =>
  call("BringInSleepFile", normalizeSleepImport, { token, ...choices });

export const forgetSleepFile = () => call("ForgetSleepFile", () => true);

export const loadSleepImports = () =>
  call("GetSleepImports", (value) =>
    value === null || Array.isArray(value)
      ? list(value).flatMap((item) => normalizeSleepImport(item) ?? [])
      : undefined,
  );

/** Deletes the nights a file brought in, and says how many there still were. */
export const undoSleepImport = (id: string) => call("UndoSleepImport", count, id);

/** A night copied from paper: the day someone fell asleep, and both times. */
export interface TypedNight {
  date: string;
  asleep: string;
  awake: string;
}

/** How many of them were kept, and how many were here already. */
export interface TypedNights {
  kept: number;
  here: number;
}

export const keepTypedNights = (zone: string, nights: TypedNight[]) =>
  call<TypedNights>(
    "KeepTypedNights",
    (value) => (isRecord(value) ? { kept: count(value.kept), here: count(value.here) } : undefined),
    { zone, nights },
  );

/** The element files are dropped on; the app looks for this name. */
export const sleepFileDropId = "sleep-file-drop";
const droppedEvent = "zeitboard:sleep-file";

/** Hears of files dropped on the window. */
export function onSleepFileDropped(
  heard: (file: SleepFile | undefined, problem: string) => void,
): () => void {
  const runtime = (globalThis as { runtime?: unknown }).runtime;
  if (!isRecord(runtime) || typeof runtime.EventsOn !== "function") return () => undefined;
  const stop = (runtime.EventsOn as (name: string, listener: (value: unknown) => void) => unknown)(
    droppedEvent,
    (value) => {
      const file = isRecord(value) ? normalizeSleepFile(value.file) : undefined;
      const problem = isRecord(value) ? text(value.problem) : "";
      heard(file, file ? "" : problem || unreadableAnswer);
    },
  );
  return typeof stop === "function" ? (stop as () => void) : () => undefined;
}
