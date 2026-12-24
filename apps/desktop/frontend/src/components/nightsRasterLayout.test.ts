import { describe, expect, it } from "vitest";
import type { RhythmActogram, RhythmSleepBand } from "../data/rhythm";
import { nightsRaster } from "./nightsRasterLayout";

const band = (civilDate: string, startHour: number, durationHours = 8): RhythmSleepBand => ({
  id: civilDate,
  day: "",
  civilDate,
  startHour,
  durationHours,
  kind: "observed",
  startLabel: "",
  wakeLabel: "",
  durationLabel: "",
  source: "",
  confidence: "High",
});
const actogram = (
  observedRows: RhythmSleepBand[],
  forecastRows: RhythmSleepBand[] = [],
): RhythmActogram => ({
  summary: "",
  observedRows,
  forecastRows,
  now: { label: "", day: "", civilDate: "2026-03-07", hour: 12 },
});

describe("nightsRaster", () => {
  it("draws a night across midnight in both its rows, the oldest day first", () => {
    const rows = nightsRaster(actogram([band("2026-03-06", 23), band("2026-03-05", 22, 1)]));
    expect(rows).toEqual([
      { civilDate: "2026-03-05", spans: [{ from: 22, to: 23, forecast: false }] },
      { civilDate: "2026-03-06", spans: [{ from: 23, to: 24, forecast: false }] },
      { civilDate: "2026-03-07", spans: [{ from: 0, to: 7, forecast: false }] },
    ]);
  });

  it("holds a month and the next three nights ahead", () => {
    const nights = Array.from({ length: 40 }, (_, index) =>
      band(
        new Date(Date.UTC(2026, 0, 1 + index)).toISOString().slice(0, 10),
        1 + (index % 5) * 0.5,
      ),
    );
    const ahead = ["2026-02-10", "2026-02-11", "2026-02-12", "2026-02-13"].map((day) =>
      band(day, 3),
    );
    const rows = nightsRaster(actogram(nights, ahead));
    expect(rows).toHaveLength(34);
    expect(rows[0]?.civilDate).toBe("2026-01-10");
    expect(rows.filter((row) => row.spans.some((span) => span.forecast))).toHaveLength(3);
  });

  it("is empty while there are no nights", () => {
    expect(nightsRaster(actogram([], [band("2026-03-07", 2)]))).toEqual([]);
  });
});
