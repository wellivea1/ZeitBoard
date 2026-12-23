import type { ReactNode } from "react";
import { ActivityNightsPanel } from "../components/ActivityNightsPanel";
import { Notice } from "../components/Notice";
import { SleepOverlapList } from "../components/SleepOverlapList";
import { Icon } from "../components/Icon";
import { Loading } from "../components/Loading";
import { PageHeader } from "../components/AppShell";
import { ScreenTabPanel, ScreenTabs, type ScreenTab } from "../components/ScreenTabs";
import { useRhythmMarkers } from "../state/rhythmMarkers";
import { useLoaded } from "../state/useLoaded";
import type { RhythmTab } from "../types";
import { ActogramPanel, DriftPanel } from "../components/RhythmVisuals";
import { estimateSourceLabel, explainRefusal } from "../data/estimateStatus";
import { loadRhythm, type RhythmData, type RhythmSource } from "../data/rhythm";
import { loadSleepSources, sleepSourcesUnavailable } from "../data/sleepEntries";
import { sleepDataChangedEvent } from "../data/sleepDataEvents";

// Context markers moved to Log in slice U-H. Recording that you travelled or
// were ill is logging; this screen is for reading what the records imply.
const rhythmTabs: ScreenTab<RhythmTab>[] = [
  { id: "actogram", label: "Actogram" },
  { id: "drift", label: "Drift" },
  { id: "sources", label: "Sources" },
];

// The evidence behind the charts: the actual correction history and the
// per-source composition of the log, never a synthetic example.
function SourcesPanel() {
  const { data } = useLoaded(loadSleepSources, {
    events: [sleepDataChangedEvent],
    fallback: sleepSourcesUnavailable,
  });
  if (!data) return <Loading />;

  const { sources, correctedCount, suppressedCount } = data;
  const corrected = data.latestCorrected;
  // A night's history lists its newest change first.
  const latestChange = corrected?.history[0];

  return (
    <>
      <aside className="panel correction-inspector" aria-labelledby="correction-title">
        <div className="panel-heading">
          <div>
            <p className="section-kicker">Corrections</p>
            <h2 id="correction-title">
              {correctedCount > 0
                ? `${correctedCount} corrected ${correctedCount === 1 ? "night" : "nights"}`
                : "No corrections yet"}
            </h2>
          </div>
          <a href="#/log/sleep">
            Edit sleep log <Icon name="chevron" />
          </a>
        </div>
        {corrected && latestChange ? (
          <>
            <dl className="correction-diff">
              <div>
                <dt>As first recorded</dt>
                <dd>
                  {corrected.startLabel} to {corrected.endLabel}
                </dd>
              </div>
              <div>
                <dt>As it counts now</dt>
                <dd>
                  {corrected.effectiveStartLabel} to {corrected.effectiveEndLabel}
                </dd>
              </div>
            </dl>
            <p className="diff-note">{latestChange.summary}</p>
            <small>
              {latestChange.createdLabel} · {latestChange.reason}.
            </small>
          </>
        ) : null}
        <Notice id="rhythm.corrections">
          A recorded night is never overwritten. Editing one adds a correction on top, and Undo in
          the sleep log adds one that takes it back, so every change can be traced.
        </Notice>
      </aside>

      <section className="panel source-conflicts-panel" aria-labelledby="local-sources-title">
        <div className="panel-heading">
          <div>
            <p className="section-kicker">Sources</p>
            <h2 id="local-sources-title">What the forecast uses</h2>
          </div>
        </div>
        {data.status === "unavailable" ? (
          <p className="rhythm-sources-empty">{data.message}</p>
        ) : sources.length > 0 ? (
          <div className="conflict-list" aria-labelledby="local-sources-title">
            {sources.map((source) => (
              <article className="conflict-row" key={`${source.source}-${source.provenance}`}>
                <div>
                  <h3>{source.source}</h3>
                  <p>
                    {source.total} {source.total === 1 ? "record" : "records"}
                    {source.corrected > 0 && `, ${source.corrected} corrected`}
                    {source.suppressed > 0 && `, ${source.suppressed} left out`}
                  </p>
                </div>
                <small>
                  {/* Not "all feed the estimate": the estimate reads only the
                      21 latest main sleeps. */}
                  {source.suppressed > 0
                    ? "Nights you left out are kept, but not used"
                    : "None left out"}
                </small>
              </article>
            ))}
          </div>
        ) : (
          <p className="rhythm-sources-empty">No sleep records yet.</p>
        )}
        {suppressedCount + correctedCount > 0 && (
          <p className="diff-note">
            You corrected {correctedCount}
            {suppressedCount > 0 && ` and left out ${suppressedCount}`}. What was first recorded is
            kept.
          </p>
        )}
        <SleepOverlapList overlaps={data.overlaps} count={data.overlapCount} />
      </section>

      <ActivityNightsPanel />
    </>
  );
}

// No forecast: say why in plain words and offer the one step most likely to help.
function NoForecastPanel({ rhythm }: { rhythm: RhythmData }) {
  if (rhythm.status === "unavailable") {
    return (
      <section
        className="panel empty-state rhythm-empty-state"
        aria-labelledby="rhythm-empty-title"
      >
        <h2 id="rhythm-empty-title">No forecast just now</h2>
        <p>
          {rhythm.message ??
            "Your rhythm could not be worked out just now. This is tried again by itself."}
        </p>
        <a className="button primary" href="#/data-sources">
          Check Data Sources
        </a>
      </section>
    );
  }
  const explanation = explainRefusal(
    rhythm.refusal ?? { code: "insufficient_data", message: rhythm.message ?? "" },
  );
  return (
    <section className="panel empty-state rhythm-empty-state" aria-labelledby="rhythm-empty-title">
      <h2 id="rhythm-empty-title">No forecast just now</h2>
      <p>{explanation.sentence}</p>
      <p>{explanation.next.body}</p>
      {explanation.next.link && (
        <a className="button primary" href={explanation.next.link.href}>
          {explanation.next.link.label}
        </a>
      )}
    </section>
  );
}

/** What Home's "How this is worked out" comes here to read. */
const howItIsWorkedOut =
  "The forecast counts on from your latest sleep, by how much your sleep moves at each time of day. " +
  "Its ranges are as wide as earlier forecasts had to be: sleep falls inside them about four times in five.";

function contextLine(rhythm: RhythmData, mode: RhythmSource): string | undefined {
  const hasRhythm = rhythm.status === "estimated";
  if (rhythm.status === "unavailable") {
    return "Your records could not be read just now. Nothing saved has changed, and this is tried again by itself.";
  }
  if (mode === "synced" && hasRhythm) return `${howItIsWorkedOut} Your own server works it out.`;
  if (mode === "fixture") {
    return "Sample data from June 2026, to show what this page looks like.";
  }
  return hasRhythm ? howItIsWorkedOut : undefined;
}

export function RhythmScreen({
  tab,
  onSelect,
}: {
  tab: RhythmTab;
  onSelect: (tab: RhythmTab) => void;
}) {
  const { data: result } = useLoaded(loadRhythm, {
    events: [sleepDataChangedEvent],
    expires: true,
  });
  // Markers are recorded in Log and *read* here: they are the context that
  // explains a jump in the actogram, so the chart would be misleading without
  // them even though nothing on this screen edits them.
  const markers = useRhythmMarkers();

  const rhythm = result?.data;
  const mode = result?.source;
  const hasRhythm = rhythm?.status === "estimated";
  const context = rhythm && mode ? contextLine(rhythm, mode) : undefined;
  const chart = (draw: (rhythm: RhythmData) => ReactNode) =>
    !rhythm ? <Loading /> : hasRhythm ? draw(rhythm) : <NoForecastPanel rhythm={rhythm} />;
  const drawActogram = (ready: RhythmData) => (
    <ActogramPanel
      actogram={ready.actogram}
      markers={mode === "fixture" ? [] : (markers.data?.markers ?? [])}
    />
  );

  return (
    <>
      <PageHeader
        title="Rhythm"
        actions={
          mode && (
            <div className="status-cluster">
              <span className="sync-dot" data-mode={mode} aria-hidden="true" />
              <span>{estimateSourceLabel(mode, hasRhythm)}</span>
            </div>
          )
        }
      />
      {/* The view refreshes itself; this line only speaks when the chart
          cannot be drawn or comes from somewhere other than this device. */}
      {context && <p className="screen-context">{context}</p>}
      <section className="rhythm-screen" aria-label="Rhythm review">
        <ScreenTabs
          name="rhythm"
          label="Rhythm views"
          tabs={rhythmTabs}
          active={tab}
          onSelect={onSelect}
        />

        <ScreenTabPanel name="rhythm" id="actogram" active={tab}>
          {chart(drawActogram)}
          {/* Without a forecast the recorded nights are still the owner's. */}
          {rhythm && !hasRhythm && rhythm.actogram.observedRows.length > 0 && drawActogram(rhythm)}
        </ScreenTabPanel>

        <ScreenTabPanel name="rhythm" id="drift" active={tab}>
          {chart((ready) => (
            <DriftPanel drift={ready.drift} />
          ))}
        </ScreenTabPanel>

        <ScreenTabPanel name="rhythm" id="sources" active={tab}>
          <SourcesPanel />
        </ScreenTabPanel>
      </section>
    </>
  );
}
