import { isCommitmentConflict, type OutlookData, type OutlookRange } from "./outlook";
import type { CalendarDay } from "./calendar";
import type { MedicationsData } from "./medications";
import type { OverviewData } from "./overview";
import {
  atOffset,
  betweenClocks,
  civilDayOffset,
  clockTime,
  dayInSentence,
  momentInSentence,
  roundToMinutes,
} from "../utils/relativeTime";
import { appLocale } from "../utils/appLocale";

// The words at the top of Home. The Almanac design leads with a sentence
// rather than a status tile: "You have been awake for about 8 hours. Sleep is
// likely to begin between 11:30 PM and 1:35 AM tonight, and you will probably
// wake between 7:15 and 10:10 AM tomorrow." Each time is a range because the
// estimate is one; nothing here claims a moment.

export type StateTone = "awake" | "asleep" | "uncertain";

export function stateTone(state: string): StateTone {
  const normalized = state.toLowerCase();
  if (
    normalized.includes("uncertain") ||
    normalized.includes("transition") ||
    normalized.includes("no sleep") ||
    normalized.includes("no forecast") ||
    normalized.includes("unavailable")
  )
    return "uncertain";
  if (normalized.includes("asleep") || normalized.includes("sleep")) return "asleep";
  return "awake";
}

export interface LeadPart {
  text: string;
  strong?: boolean;
}

/** "about 8 hours" once it is long enough that minutes are noise. */
export function awakeFor(label: string) {
  const hours = Number(/(\d+)\s*hours?/.exec(label)?.[1] ?? NaN);
  const minutes = Number(/(\d+)\s*minutes?/.exec(label)?.[1] ?? 0);
  if (!Number.isFinite(hours) || hours < 2) return label;
  const rounded = Math.round(hours + minutes / 60);
  return `about ${rounded} hours`;
}

function sentence(text: string) {
  const trimmed = text.trim();
  return /[.!?]$/.test(trimmed) ? trimmed : `${trimmed}.`;
}

/** The ranges the desktop reads off the timeline, to five minutes. */
function edges(value: OutlookRange | undefined) {
  if (!value) return undefined;
  return {
    start: roundToMinutes(new Date(value.start), 5),
    end: roundToMinutes(new Date(value.end), 5),
  };
}

/** Before the first forecast: how far there is to go, counted in nights. */
function beforeForecast(overview: OverviewData, say: (text: string) => void) {
  const progress = overview.progress;
  const refusal = overview.status === "refused" ? overview.refusal : undefined;
  if (refusal && refusal.code !== "insufficient_data") {
    say("There is no forecast just now.");
  } else if (!progress) {
    say("There is not enough recorded sleep to look ahead yet.");
  } else if (progress.nights > 0) {
    say(
      `You have recorded ${progress.nights} of the ${progress.needed} nights ZeitBoard needs before it can look ahead.`,
    );
  } else {
    // Naps and short sleeps may be on record. They are not what it waits for.
    const nothing = overview.status === "empty" ? "Nothing" : "No main sleep";
    say(`${nothing} is recorded yet. ZeitBoard looks ahead once it has ${progress.needed} nights.`);
  }
}

/**
 * `sourceNote` is the likely cause of an estimate that is not current, from
 * the phone's source reports; it follows the freshness explanation.
 */
export function leadParts(
  overview: OverviewData,
  outlook: OutlookData,
  now = new Date(),
  sourceNote?: string,
  /** When "I am going to sleep" was tapped and not yet answered by a wake. */
  markedSleepAt?: string,
) {
  const parts: LeadPart[] = [];
  const say = (text: string) => parts.push({ text });
  const mark = (text: string) => parts.push({ text, strong: true });

  // A tap is not a record, so the forecast does not move for it. But a page
  // that says "you have been awake for nine hours" to someone who has just
  // said they are going to sleep reads as not having heard.
  const marked = markedSleepAt ? new Date(markedSleepAt) : undefined;
  if (marked && Number.isFinite(marked.getTime()) && overview.status !== "unavailable") {
    say("You marked going to sleep ");
    mark(momentInSentence(marked, now));
    say(". Tap “I woke up” when you get up, and the night is recorded.");
    // Said only where a forecast is drawn: on records too old, none is.
    if (overview.status === "estimated" && overview.freshness.state !== "withheld") {
      say(" Until then the forecast below runs from your last recorded night.");
    }
    return parts;
  }

  if (overview.status === "unavailable") {
    say("Your records could not be read just now. Nothing saved has changed.");
    return parts;
  }
  if (overview.status !== "estimated") {
    beforeForecast(overview, say);
    return parts;
  }

  const tone = stateTone(overview.state);
  if (!overview.freshness.trusted) {
    say(`${sentence(overview.freshness.explanation)} `);
    if (sourceNote) say(`${sourceNote} `);
  } else if (tone === "awake" && overview.timeSinceWake)
    say(`You have been awake for ${awakeFor(overview.timeSinceWake)}. `);
  else if (tone === "asleep") say("The forecast places you in a sleep now. ");
  else say(`${sentence(overview.state)} `);

  const available = outlook.status === "available";
  const onset = available ? edges(outlook.sleepOnset) : undefined;
  const wake = available ? edges(outlook.wake) : undefined;

  if (onset) {
    const [a, b] = betweenClocks(onset.start, onset.end);
    if (onset.start.getTime() <= now.getTime() + 5 * 60_000) {
      say("Sleep is likely any time before ");
      mark(b);
    } else {
      say("Sleep is likely to begin between ");
      mark(a);
      say(" and ");
      mark(b);
    }
    say(` ${dayInSentence(onset.start, now)}`);
    if (wake) {
      const [c, d] = betweenClocks(wake.start, wake.end);
      say(", and you will probably wake between ");
      mark(c);
      say(" and ");
      mark(d);
      say(` ${dayInSentence(wake.end, now)}.`);
    } else say(".");
  } else if (wake) {
    const [c, d] = betweenClocks(wake.start, wake.end);
    say("This sleep is likely to end between ");
    mark(c);
    say(" and ");
    mark(d);
    say(` ${dayInSentence(wake.end, now)}.`);
  } else if (
    overview.freshness.trusted &&
    outlook.status === "available" &&
    overview.nextSleepWindow.label
  ) {
    // No timeline to measure from: the estimate's own label, once. A stale or
    // withheld outlook gets nothing here; its figure says why.
    say("Sleep is likely ");
    mark(overview.nextSleepWindow.label);
    say(".");
  }
  return parts;
}

/** An imported event, a time accepted in Plan, or a scheduled dose. */
export type DiaryKind = "event" | "task" | "dose";

export interface DiaryEntry {
  key: string;
  at: Date;
  time: string;
  title: string;
  kind: DiaryKind;
  note?: string;
}

export interface DiaryDay {
  key: string;
  label: string;
  entries: DiaryEntry[];
}

function dayLabel(date: Date, now: Date) {
  const offset = civilDayOffset(date, now);
  if (offset === 0) return "Today";
  if (offset === 1) return "Tomorrow";
  // "Sunday 27": the locale's own order put the number first.
  return `${date.toLocaleDateString(appLocale, { weekday: "long" })} ${date.getDate()}`;
}

/**
 * What is fixed in the days ahead, by day: calendar events, the times you
 * accepted in Plan (the calendar holds those too) and scheduled doses. Events
 * come from the calendar rather than the forecast so they stay listed while
 * the forecast is withheld; the forecast only adds a note where an event sits
 * on a boundary it cannot place. Plan › Week draws the same things on a grid.
 */
export function diaryDays(
  calendar: CalendarDay[],
  outlook: OutlookData,
  medications: MedicationsData | null,
  now = new Date(),
  horizonHours = 72,
): DiaryDay[] {
  const until = now.getTime() + horizonHours * 3_600_000;
  const entries: DiaryEntry[] = [];

  const minuteKey = (title: string, at: Date) => `${title}|${Math.round(at.getTime() / 60_000)}`;
  const notes = new Map<string, string>();
  if (outlook.status === "available") {
    for (const commitment of outlook.commitments) {
      if (commitment.offsetHours === undefined || !isCommitmentConflict(commitment)) continue;
      const at = atOffset(outlook.horizonStart, commitment.offsetHours);
      if (at && commitment.conflictLabel)
        notes.set(minuteKey(commitment.title, at), commitment.conflictLabel);
    }
  }

  const seen = new Set<string>();
  for (const day of calendar) {
    for (const event of day.events) {
      if (seen.has(event.eventId)) continue;
      const at = new Date(event.startAt);
      const end = new Date(event.endAt);
      // Still under way counts; finished does not.
      const endsAt = event.pointInTime ? at.getTime() : end.getTime();
      if (Number.isNaN(at.getTime()) || endsAt < now.getTime() || at.getTime() > until) continue;
      seen.add(event.eventId);
      const note = notes.get(minuteKey(event.title, at));
      entries.push({
        key: `event-${event.eventId}`,
        at,
        time: event.allDay ? "All day" : clockTime(at),
        title: event.title,
        kind: event.ownership === "app_owned" ? "task" : "event",
        ...(note ? { note } : {}),
      });
    }
  }
  for (const medication of medications?.medications ?? []) {
    if (!medication.active || !medication.schedule) continue;
    for (const occurrence of medication.schedule.forecast.occurrences) {
      const at = new Date(occurrence.at);
      if (at.getTime() < now.getTime() || at.getTime() > until) continue;
      entries.push({
        key: `dose-${medication.medicationId}-${occurrence.at}`,
        at,
        time: clockTime(at),
        title: medication.label,
        kind: "dose",
      });
    }
  }

  entries.sort((a, b) => a.at.getTime() - b.at.getTime());
  const days: DiaryDay[] = [];
  for (const entry of entries) {
    // An event under way sits under today, whenever it began.
    const day = entry.at.getTime() < now.getTime() ? now : entry.at;
    const key = day.toDateString();
    let group = days.find((candidate) => candidate.key === key);
    if (!group) {
      group = { key, label: dayLabel(day, now), entries: [] };
      days.push(group);
    }
    group.entries.push(entry);
  }
  return days;
}
