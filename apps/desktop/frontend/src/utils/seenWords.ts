import type { Device } from "../data/devices";
import { appLocale } from "./appLocale";
import { civilDayOffset, momentInSentence } from "./relativeTime";

const MINUTE = 60_000;

/**
 * How a device stands: "In step 4 minutes ago", "In step today at 2:51 PM", and
 * after two days without a word "Not in touch since November 2".
 */
export function seenWords(device: Device, now: Date) {
  const seen = device.lastSeenAt ? new Date(device.lastSeenAt) : undefined;
  if (!seen) return "Not in touch yet";
  const minutes = Math.floor((now.getTime() - seen.getTime()) / MINUTE);
  if (minutes < 2) return "In step just now";
  if (minutes < 60) return `In step ${minutes} minutes ago`;
  if (civilDayOffset(seen, now) >= -2) return `In step ${momentInSentence(seen, now)}`;
  const day = seen.toLocaleDateString(appLocale, {
    month: "long",
    day: "numeric",
    ...(seen.getFullYear() === now.getFullYear() ? {} : { year: "numeric" }),
  });
  return `Not in touch since ${day}`;
}
