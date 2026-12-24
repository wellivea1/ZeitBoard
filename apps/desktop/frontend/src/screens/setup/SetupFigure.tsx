import { NightsRaster } from "../../components/NightsRaster";
import { NightsTally } from "../../components/NightsTally";
import { loadRhythm, type RhythmData } from "../../data/rhythm";
import { sleepDataChangedEvent } from "../../data/sleepDataEvents";
import type { OverviewData } from "../../data/overview";
import { useLoaded } from "../../state/useLoaded";

/** The nights as they come in, and the forecast from the seventh on. */
export function SetupFigure({ overview }: { overview: OverviewData }) {
  const { data: rhythm } = useLoaded<RhythmData | null>(async () => (await loadRhythm()).data, {
    events: [sleepDataChangedEvent],
    fallback: () => null,
  });
  const progress = overview.progress;
  const recorded = rhythm?.actogram.observedRows.length ?? 0;
  const forecast = (rhythm?.actogram.forecastRows.length ?? 0) > 0;
  return (
    <figure className="setup-figure">
      <figcaption>
        <span className="figure-number">Fig. 1</span> <em>Your nights so far</em>
      </figcaption>
      {rhythm && recorded > 0 && !(progress && progress.nights < progress.needed) ? (
        <>
          <NightsRaster
            actogram={rhythm.actogram}
            label={`Your last weeks of nights${forecast ? ", and the next ones expected" : ""}`}
          />
          <small>
            {forecast ? "The last weeks. The fainter nights are the forecast." : "The last weeks."}
          </small>
        </>
      ) : (
        <NightsTally nights={progress?.nights ?? 0} needed={progress?.needed ?? 7}>
          With a week of them, ZeitBoard can forecast the next days.
        </NightsTally>
      )}
    </figure>
  );
}
