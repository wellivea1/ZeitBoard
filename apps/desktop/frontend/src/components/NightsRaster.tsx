import type { RhythmActogram } from "../data/rhythm";
import { useWindowClock } from "../utils/windowClock";
import { formatCivilDate } from "./timeProbeLogic";
import { nightsRaster, type RasterRow } from "./nightsRasterLayout";

const ROW = 11;
const BAR = 8;
const hours = {
  "12": ["12a", "6a", "12p", "6p", "12a"],
  "24": ["00", "06", "12", "18", "24"],
};

const outline = (rows: RasterRow[], forecast: boolean) =>
  rows
    .flatMap((row, index) =>
      row.spans
        .filter((span) => span.forecast === forecast)
        .map((span) => `M${span.from} ${index * ROW}H${span.to}v${BAR}H${span.from}z`),
    )
    .join("");

/** The last month of nights, and the ones ahead once there is a forecast. */
export function NightsRaster({ actogram, label }: { actogram: RhythmActogram; label: string }) {
  const clock = useWindowClock();
  const rows = nightsRaster(actogram);
  const height = rows.length * ROW;
  return (
    <div className="nights-raster" role="img" aria-label={label}>
      <div className="nights-raster-hours" aria-hidden="true">
        {hours[clock].map((hour, index) => (
          <span key={index}>{hour}</span>
        ))}
      </div>
      <div className="nights-raster-dates" style={{ height }} aria-hidden="true">
        {rows.map(
          (row, index) =>
            index % 7 === 0 && (
              <span key={row.civilDate} style={{ top: index * ROW }}>
                {formatCivilDate(row.civilDate, 0, false)}
              </span>
            ),
        )}
      </div>
      <svg
        viewBox={`0 0 24 ${height}`}
        style={{ height }}
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <path
          className="is-day"
          d={rows.map((_, index) => `M0 ${index * ROW}h24v${BAR}h-24z`).join("")}
        />
        <path className="is-recorded" d={outline(rows, false)} />
        <path className="is-forecast" d={outline(rows, true)} />
      </svg>
    </div>
  );
}
