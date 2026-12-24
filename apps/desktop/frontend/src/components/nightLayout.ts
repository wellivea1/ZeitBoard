import { civilClock } from "../utils/sleepWording";

export const DAY_MINUTES = 24 * 60;

/** The pieces of the clock a night covers, in minutes after midnight. */
export function nightPieces(startLocal: string, endLocal: string): [number, number][] {
  const start = civilClock(startLocal);
  const end = civilClock(endLocal);
  if (!start || !end) return [];
  if (end.getTime() - start.getTime() >= DAY_MINUTES * 60_000) return [[0, DAY_MINUTES]];
  const from = start.getHours() * 60 + start.getMinutes();
  const to = end.getHours() * 60 + end.getMinutes();
  if (to > from) return [[from, to]];
  return to === 0
    ? [[from, DAY_MINUTES]]
    : [
        [0, to],
        [from, DAY_MINUTES],
      ];
}
