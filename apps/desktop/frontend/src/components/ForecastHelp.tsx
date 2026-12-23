import { HelpNote } from "./HelpNote";

const title = "How the forecast is made";

/** How the forecast is made, behind a "?" wherever one is shown. */
export function ForecastHelp() {
  return (
    <HelpNote label={title}>
      <h2>{title}</h2>
      <p>
        It counts on from your latest sleep, by how much your sleep moves at each time of day. It
        does not measure your body clock.
      </p>
      <p>
        Its ranges are as wide as earlier forecasts had to be: sleep falls inside them about four
        times in five.
      </p>
    </HelpNote>
  );
}
