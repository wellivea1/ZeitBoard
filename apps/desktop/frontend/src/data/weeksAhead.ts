import { findWailsMethod, hasDesktopBridge, type WailsRoot } from "./wailsBridge";

// Plan › Weeks ahead (ADR-0079): for each day of the next six weeks, when
// sleep is likely, and whether the hours asked about are likely waking time.

export type DayFit = "awake" | "part" | "unsure" | "asleep" | "closed";
export type BookedFit = "awake" | "unsure" | "asleep";

export interface HourSpan {
  fromHour: number;
  toHour: number;
  title?: string;
}

export interface SleepBand extends HourSpan {
  kind: "asleep" | "uncertain";
}

export interface DayAhead {
  civilDate: string;
  weekday: number;
  bands: SleepBand[];
  open: HourSpan[];
  events: HourSpan[];
  fit: DayFit;
  awakeLabel?: string;
}

export interface WeeksAheadData {
  status: "available" | "unavailable";
  message?: string;
  choices: { id: string; name: string; words: string }[];
  hoursId: string;
  summary?: string;
  reach?: string;
  basis?: string;
  days: DayAhead[];
  booked: { title: string; startAt: string; endAt: string; fit: BookedFit }[];
}

type UnknownRecord = Record<string, unknown>;

const fits: DayFit[] = ["awake", "part", "unsure", "asleep", "closed"];

function isRecord(value: unknown): value is UnknownRecord {
  return typeof value === "object" && value !== null;
}

function str(value: unknown): string | undefined {
  return typeof value === "string" && value.length > 0 ? value : undefined;
}

function span(value: unknown): HourSpan | undefined {
  if (!isRecord(value)) return undefined;
  const { fromHour, toHour } = value;
  if (typeof fromHour !== "number" || typeof toHour !== "number") return undefined;
  if (!(fromHour >= 0 && toHour <= 24 && toHour > fromHour)) return undefined;
  const title = str(value.title);
  return { fromHour, toHour, ...(title ? { title } : {}) };
}

function list<T>(value: unknown, read: (item: unknown) => T | undefined): T[] {
  return Array.isArray(value)
    ? value.map(read).filter((item): item is T => item !== undefined)
    : [];
}

/** One day of the weeks ahead, or of a figure under an assistant's answer. */
export function normalizeDayAhead(value: unknown): DayAhead | undefined {
  if (!isRecord(value)) return undefined;
  const civilDate = str(value.civilDate);
  const fit = fits.find((known) => known === value.fit);
  if (!civilDate || !/^\d{4}-\d{2}-\d{2}$/.test(civilDate) || !fit) return undefined;
  if (typeof value.weekday !== "number") return undefined;
  const awakeLabel = str(value.awakeLabel);
  return {
    civilDate,
    weekday: value.weekday,
    bands: list(value.bands, (item): SleepBand | undefined => {
      const at = span(item);
      const kind = isRecord(item) ? item.kind : undefined;
      return at && (kind === "asleep" || kind === "uncertain") ? { ...at, kind } : undefined;
    }),
    open: list(value.open, span),
    events: list(value.events, span),
    fit,
    ...(awakeLabel ? { awakeLabel } : {}),
  };
}

export function normalizeWeeksAhead(value: unknown): WeeksAheadData | undefined {
  if (!isRecord(value)) return undefined;
  if (value.status !== "available" && value.status !== "unavailable") return undefined;
  const hoursId = str(value.hoursId);
  const days = list(value.days, normalizeDayAhead);
  // A day that cannot be read would leave a gap that looks like a day off.
  if (!hoursId || !Array.isArray(value.days) || days.length !== value.days.length) return undefined;
  const optional = (key: "message" | "summary" | "reach" | "basis") => {
    const text = str(value[key]);
    return text ? { [key]: text } : {};
  };
  return {
    status: value.status,
    ...optional("message"),
    ...optional("summary"),
    ...optional("reach"),
    ...optional("basis"),
    hoursId,
    choices: list(value.choices, (item) => {
      if (!isRecord(item)) return undefined;
      const id = str(item.id);
      const name = str(item.name);
      const words = str(item.words);
      return id && name && words ? { id, name, words } : undefined;
    }),
    days,
    booked: list(value.booked, (item) => {
      if (!isRecord(item)) return undefined;
      const title = str(item.title);
      const startAt = str(item.startAt);
      const endAt = str(item.endAt);
      const fit = (["awake", "unsure", "asleep"] as const).find((known) => known === item.fit);
      return title && startAt && endAt && fit ? { title, startAt, endAt, fit } : undefined;
    }),
  };
}

const unavailable = (message: string): WeeksAheadData => ({
  status: "unavailable",
  message,
  hoursId: "any",
  choices: [],
  days: [],
  booked: [],
});

export async function loadWeeksAhead(
  hoursId: string,
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<WeeksAheadData> {
  const method = findWailsMethod(root, ["GetWeeksAhead"]);
  if (!method) {
    return unavailable(
      hasDesktopBridge(root)
        ? "The weeks ahead could not be read. They are tried again by themselves."
        : "Open the ZeitBoard app to look weeks ahead.",
    );
  }
  try {
    const result = normalizeWeeksAhead(await method({ hoursId }));
    if (result) return result;
  } catch {
    // Said below; nothing saved has changed.
  }
  return unavailable("The weeks ahead could not be read. They are tried again by themselves.");
}
