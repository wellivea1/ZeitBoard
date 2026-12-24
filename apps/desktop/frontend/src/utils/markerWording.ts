import { appLocale } from "./appLocale";
import { civilMinute } from "./civilTime";
import { civilClock } from "./sleepWording";
import { clockRange, clockTime } from "./relativeTime";

/** "Dec 2, 9:00 AM – Dec 5, 8:00 PM", on the clock of the place it was noted in. */
export function markerRange(
  marker: { startAt: string; endAt?: string; zoneId: string; rangeLabel: string },
  now = new Date(),
) {
  const wall = (at: string) => civilClock(civilMinute(Date.parse(at), marker.zoneId));
  const day = (date: Date) =>
    date.toLocaleDateString(appLocale, {
      month: "short",
      day: "numeric",
      ...(date.getFullYear() === now.getFullYear() ? {} : { year: "numeric" }),
    });
  const start = wall(marker.startAt);
  const end = marker.endAt ? wall(marker.endAt) : undefined;
  if (!start) return marker.rangeLabel;
  if (!end) return `From ${day(start)}, ${clockTime(start)}`;
  return start.toDateString() === end.toDateString()
    ? `${day(start)}, ${clockRange(start, end)}`
    : `${day(start)}, ${clockTime(start)} – ${day(end)}, ${clockTime(end)}`;
}
