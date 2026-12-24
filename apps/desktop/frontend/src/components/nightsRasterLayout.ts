import type { RhythmActogram, RhythmSleepBand } from "../data/rhythm";
import { addCivilDays } from "../data/calendar";

// The last month of nights as a figure of its own: a row for each day, midnight
// to midnight, the oldest on top, with the nights ahead below. A sleep across
// midnight goes on in the next row.

export interface RasterSpan {
  /** Hours from the row's midnight. */
  from: number;
  to: number;
  forecast: boolean;
}

export interface RasterRow {
  civilDate: string;
  spans: RasterSpan[];
}

export const MONTH = 31;
const AHEAD = 3;

const dayNumber = (civilDate: string) =>
  Math.round(Date.parse(`${civilDate}T00:00:00Z`) / 86_400_000);

export function nightsRaster(actogram: RhythmActogram, days = MONTH): RasterRow[] {
  const recorded = actogram.observedRows;
  const last = recorded.reduce(
    (latest, band) => (band.civilDate > latest ? band.civilDate : latest),
    "",
  );
  if (!last) return [];
  const ahead = [...actogram.forecastRows]
    .sort((one, other) => one.civilDate.localeCompare(other.civilDate))
    .slice(0, AHEAD);
  const first = addCivilDays(last, 1 - days);
  const from = dayNumber(first);
  const bands: { band: RhythmSleepBand; forecast: boolean }[] = [
    ...recorded.map((band) => ({ band, forecast: false })),
    ...ahead.map((band) => ({ band, forecast: true })),
  ];
  let count = days;
  const spans = new Map<number, RasterSpan[]>();
  for (const { band, forecast } of bands) {
    const day = dayNumber(band.civilDate) - from;
    let start = band.startHour;
    const end = start + band.durationHours;
    while (start < end) {
      const row = day + Math.floor(start / 24);
      const midnight = Math.floor(start / 24) * 24;
      const stop = Math.min(end, midnight + 24);
      if (row >= 0) {
        spans.set(row, [
          ...(spans.get(row) ?? []),
          { from: start - midnight, to: stop - midnight, forecast },
        ]);
        count = Math.max(count, row + 1);
      }
      start = stop;
    }
  }
  // Rows before the first night would say that nothing was recorded, when
  // recording had not begun.
  const rows = Array.from({ length: count }, (_, row) => ({
    civilDate: addCivilDays(first, row),
    spans: spans.get(row) ?? [],
  }));
  const begins = rows.findIndex((row) => row.spans.length > 0);
  return rows.slice(Math.max(0, Math.min(begins, rows.length - 1)));
}
