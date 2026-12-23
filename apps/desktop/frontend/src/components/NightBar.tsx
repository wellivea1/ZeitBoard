import { axisHour } from "../utils/relativeTime";
import { DAY_MINUTES, nightPieces } from "./nightLayout";

// When a night fell on the clock, from midnight to midnight. One that crosses
// midnight is in two pieces, and down a list of nights the pieces drift the way
// the sleep does. The times are said beside it, so to a screen reader it is
// nothing.

export function NightBar({ startLocal, endLocal }: { startLocal: string; endLocal: string }) {
  return (
    <span className="night-bar" aria-hidden="true">
      {nightPieces(startLocal, endLocal).map(([from, to]) => (
        <i
          style={{
            left: `${(from / DAY_MINUTES) * 100}%`,
            width: `${((to - from) / DAY_MINUTES) * 100}%`,
          }}
          key={from}
        />
      ))}
    </span>
  );
}

/** The hours over a column of bars. */
export function NightAxis() {
  return (
    <span className="night-axis" aria-hidden="true">
      {[0, 6, 12, 18, 24].map((hour) => (
        <span style={{ left: `${(hour / 24) * 100}%` }} key={hour}>
          {axisHour(hour)}
        </span>
      ))}
    </span>
  );
}
