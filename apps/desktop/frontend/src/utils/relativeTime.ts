// Short, relative time wording for glanceable surfaces.
//
// The backend's labels are complete and unambiguous — "Thu Sep 24, 11:30 PM EDT
// to Fri Sep 25, 10:08 AM EDT" — which is right for a record and too long to
// read at a glance. Where a screen knows the instant, it says "Tonight 11:30 PM
// – 1:35 AM" instead: the day relative to today, the clock, and nothing
// repeated.

import { appLocale } from "./appLocale";
import { windowClock, type Clock } from "./windowClock";

const HOUR = 3_600_000;

// Built once per clock: a formatter is not free, and these run for every label.
const timeFormats = new Map<string, Intl.DateTimeFormat>();

function timeFormat(options: { minute: boolean; timeZone?: string; clock?: Clock }) {
  const clock = options.clock ?? windowClock();
  const key = `${clock}/${options.minute}/${options.timeZone ?? ""}`;
  let format = timeFormats.get(key);
  if (!format) {
    format = new Intl.DateTimeFormat(appLocale, {
      ...(clock === "24"
        ? { hour: "2-digit", minute: "2-digit", hourCycle: "h23" }
        : { hour: "numeric", ...(options.minute ? { minute: "2-digit" } : {}), hourCycle: "h12" }),
      ...(options.timeZone ? { timeZone: options.timeZone } : {}),
    });
    timeFormats.set(key, format);
  }
  return format;
}

function startOfDay(date: Date) {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
}

/** Whole civil days from `now` to `date`, in local time. */
export function civilDayOffset(date: Date, now: Date) {
  return Math.round((startOfDay(date) - startOfDay(now)) / (24 * HOUR));
}

// Before five in the morning still belongs to the night before it.
const smallHours = (date: Date) => date.getHours() < 5;

/**
 * Whether a moment is tonight, as people say it: this evening from six, and the
 * small hours that follow, though the calendar calls those tomorrow. In the
 * small hours themselves it is the night under way, not the evening ahead.
 */
function isTonight(date: Date, now: Date) {
  const offset = civilDayOffset(date, now);
  if (smallHours(date)) return offset === (smallHours(now) ? 0 : 1);
  return offset === 0 && date.getHours() >= 18 && !smallHours(now);
}

/**
 * "Tonight" for the night coming or under way, "Today" for the rest of today,
 * "Tomorrow", then a weekday for the rest of the week and a date beyond it.
 */
export function relativeDay(date: Date, now: Date) {
  if (isTonight(date, now)) return "Tonight";
  const offset = civilDayOffset(date, now);
  if (offset === 0) return "Today";
  if (offset === 1) return "Tomorrow";
  if (offset === -1) return "Yesterday";
  if (offset > 1 && offset < 7) return date.toLocaleDateString(appLocale, { weekday: "long" });
  return date.toLocaleDateString(appLocale, { weekday: "short", month: "short", day: "numeric" });
}

function clockParts(date: Date, timeZone?: string) {
  const parts = timeFormat({ minute: true, timeZone }).formatToParts(date);
  const part = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((candidate) => candidate.type === type)?.value ?? "";
  // The 24-hour clock has no day period, and then ranges repeat nothing anyway.
  return { clock: `${part("hour")}:${part("minute")}`, dayPeriod: part("dayPeriod") };
}

/** "3:04 PM", or "15:04" on the 24-hour clock. */
export function clockTime(date: Date, timeZone?: string) {
  return timeFormat({ minute: true, timeZone }).format(date);
}

function civilInstant(hour: number, minute: number) {
  return new Date(Date.UTC(2000, 0, 1, hour, minute));
}

/**
 * A time of day from hours and minutes past midnight: "3:04 PM" or "15:04", on
 * the window's clock unless another is named.
 */
export function timeOfDay(hour: number, minute = 0, clock?: Clock) {
  return timeFormat({ minute: true, timeZone: "UTC", clock }).format(civilInstant(hour, minute));
}

/**
 * An hour on an axis or a gutter. The twelve-hour clock writes "3 AM" and names
 * the day's edges, "Midnight" and "Noon"; the 24-hour clock writes "03:00",
 * "12:00", and "24:00" at the far edge.
 */
export function axisHour(hour: number) {
  if (windowClock() === "24") return hour === 24 ? "24:00" : hourOfDay(hour);
  if (hour === 12) return "Noon";
  if (hour === 0 || hour === 24) return "Midnight";
  return hourOfDay(hour);
}

/**
 * A time of day for an axis or a gutter: "6 PM" on the hour and "6:20 PM" off
 * it, or "18:00" and "18:20" on the 24-hour clock.
 */
export function hourOfDay(hour: number, minute = 0) {
  return timeFormat({ minute: minute !== 0, timeZone: "UTC" }).format(civilInstant(hour, minute));
}

/** "7:15 – 10:10 AM", or "11:30 PM – 1:35 AM" when the halves of the day differ. */
export function clockRange(start: Date, end: Date, timeZone?: string) {
  const a = clockParts(start, timeZone);
  const b = clockParts(end, timeZone);
  if (a.dayPeriod && a.dayPeriod === b.dayPeriod) return `${a.clock} – ${b.clock} ${b.dayPeriod}`;
  return `${clockTime(start, timeZone)} – ${clockTime(end, timeZone)}`;
}

/**
 * The two ends of a range for a sentence's "between A and B": ["7:15", "10:10
 * AM"] when the halves of the day agree, else ["11:30 PM", "1:35 AM"].
 */
export function betweenClocks(start: Date, end: Date): [string, string] {
  const a = clockParts(start);
  const b = clockParts(end);
  if (a.dayPeriod && a.dayPeriod === b.dayPeriod) return [a.clock, `${b.clock} ${b.dayPeriod}`];
  return [clockTime(start), clockTime(end)];
}

/** "tonight", "tomorrow", "on Saturday": the day a moment falls on, for a sentence. */
export function dayInSentence(date: Date, now: Date) {
  const day = relativeDay(date, now);
  return ["Today", "Tonight", "Tomorrow", "Yesterday"].includes(day)
    ? day.toLowerCase()
    : `on ${day}`;
}

/** "between 11:15 PM and 9:45 AM tonight": a range, for a sentence. */
export function rangeInSentence(start: Date, end: Date, now: Date) {
  const [from, to] = betweenClocks(start, end);
  return `between ${from} and ${to} ${dayInSentence(start, now)}`;
}

/**
 * What to say of a time that a predicted sleep covers. The forecast is a range,
 * so it is a "may": someone can be awake at either end of it.
 */
export function likelySleepNote(start: Date, end: Date, now: Date) {
  return `You may be asleep then: sleep is likely ${rangeInSentence(roundToMinutes(start, 5), roundToMinutes(end, 5), now)}.`;
}

/** "today at 2:51 PM", "on Monday at 9:00 AM": a moment, for a sentence. */
export function momentInSentence(date: Date, now: Date) {
  return `${dayInSentence(date, now)} at ${clockTime(date)}`;
}

/** "lapses tomorrow at 9:12 PM": until when a suggestion can be answered. */
export function lapseWording(expiresAt: string, now: Date) {
  return `lapses ${momentInSentence(new Date(expiresAt), now)}`;
}

/** "Tonight 11:30 PM – 1:35 AM", named by the day the range begins. */
export function relativeRange(start: Date, end: Date, now: Date) {
  return `${relativeDay(start, now)} ${clockRange(start, end)}`;
}

/** Rounds to the nearest `minutes`, for ranges whose uncertainty is in hours. */
export function roundToMinutes(date: Date, minutes: number) {
  const step = minutes * 60_000;
  return new Date(Math.round(date.getTime() / step) * step);
}

/** The instant `offsetHours` after `start`, or undefined without a start. */
export function atOffset(start: string | undefined, offsetHours: number) {
  if (!start) return undefined;
  const base = Date.parse(start);
  if (!Number.isFinite(base)) return undefined;
  return new Date(base + offsetHours * HOUR);
}

/**
 * Relative wording for an exact block, or the supplied label when the block is
 * not known. Used where a DTO carries both the full label and the instants.
 */
export function blockWording(
  startAt: string | undefined,
  endAt: string | undefined,
  fallback: string,
  now = new Date(),
) {
  const start = startAt ? new Date(startAt) : undefined;
  const end = endAt ? new Date(endAt) : undefined;
  if (!start || !end || Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) {
    return fallback;
  }
  return relativeRange(start, end, now);
}
