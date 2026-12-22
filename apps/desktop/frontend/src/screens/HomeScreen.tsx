import { Fragment, useCallback, useEffect, useState } from "react";
import { estimateSourceLabel } from "../data/estimateStatus";
import { Diary, Doses, NeedsYou } from "../components/HomeColumns";
import { HomeSetup } from "../components/HomeSetup";
import { HomeSharing } from "../components/HomeSharing";
import { HomeSetupGuide } from "../components/HomeSetupGuide";
import { Notice } from "../components/Notice";
import { OutlookPanel } from "../components/OutlookPanel";
import { QuickLogBar } from "../components/QuickLogBar";
import { StatusBar } from "../components/StatusBar";
import { loadOverview } from "../data/backend";
import {
  calendarDataChangedEvent,
  loadCalendar,
  todayCivilDate,
  type CalendarDay,
} from "../data/calendar";
import { outlookFixture, overviewFixture } from "../data/fixture";
import { diaryDays, leadParts, stateTone } from "../data/homeLead";
import {
  hasLocalMedicationService,
  loadMedications,
  logMedicationEvent,
  medicationDataChangedEvent,
  notifyMedicationDataChanged,
  type MedicationEventInput,
  type MedicationsData,
} from "../data/medications";
import { loadOutlook, outlookUnavailable } from "../data/outlook";
import { hasOwnerEventService } from "../data/ownerEvents";
import { overviewUnavailable } from "../data/overview";
import type { QuickLogState } from "../data/quickLog";
import { sleepDataChangedEvent, notifySleepDataChanged } from "../data/sleepDataEvents";
import { loadSourceStatuses, sourceNote } from "../data/sourceStatus";
import { useLoaded } from "../state/useLoaded";
import { hasDesktopBridge } from "../data/wailsBridge";
import { localZone } from "../utils/civilTime";
import { createCoalescedRefresh } from "../utils/coalescedRefresh";
import { subscribeProjectionRefresh } from "../utils/projectionRefresh";
import type { OverviewSource } from "../data/overview";

// Home, set as an almanac page (ui-refactor-plan.md §14). It leads with a
// sentence, not a status tile: how long you have been awake, when sleep is
// likely to begin, when you will probably wake. Under it the next three days
// as a figure, then three columns: what is waiting on you, what is in the
// diary, and the doses to record. The state tile, the next-sleep panel and the
// "Coming up" list it replaces each restated part of that sentence.

function useHomeProjection() {
  const desktop = hasDesktopBridge();
  const [overview, setOverview] = useState(desktop ? overviewUnavailable : overviewFixture);
  const [mode, setMode] = useState<OverviewSource>(desktop ? "local" : "fixture");
  const [outlook, setOutlook] = useState(desktop ? outlookUnavailable : outlookFixture);
  const [loading, setLoading] = useState(desktop);

  useEffect(() => {
    const refresh = createCoalescedRefresh(
      () => Promise.all([loadOverview(), loadOutlook(globalThis as never, outlookFixture)]),
      ([overviewResult, outlookResult]) => {
        setOverview(overviewResult.data);
        setMode(overviewResult.source);
        setOutlook(outlookResult);
        setLoading(false);
      },
    );
    const request = () => refresh.request();
    const unsubscribe = subscribeProjectionRefresh(request, sleepDataChangedEvent);
    return () => {
      unsubscribe();
      refresh.dispose();
    };
  }, []);

  return { overview, mode, outlook, loading };
}

// The diary reads the calendar itself: events stay listed while the forecast
// is withheld, and the times accepted in Plan are calendar events too.
async function loadDiary(): Promise<CalendarDay[]> {
  const zoneId = localZone();
  const result = await loadCalendar({ startCivilDate: todayCivilDate(zoneId), days: 4, zoneId });
  return result.data.days;
}

// Undefined while the medications are read, and null when they could not be.
function useHomeMedications() {
  const { data, set } = useLoaded<MedicationsData | null>(loadMedications, {
    events: [medicationDataChangedEvent],
    fallback: () => null,
  });
  const [busy, setBusy] = useState(false);
  const log = async (input: MedicationEventInput) => {
    setBusy(true);
    try {
      // Kept over a read that started earlier, which would not have the dose.
      set(await logMedicationEvent(input));
      notifyMedicationDataChanged();
    } finally {
      setBusy(false);
    }
  };
  const available = hasLocalMedicationService() && Boolean(data && data.status !== "unavailable");
  return { data, busy, available, log };
}

// The contract's wording is complete; a footer only needs the number.
function compactDrift(label: string) {
  return label.replace(/ minutes per observed sleep cycle$/, " min per cycle");
}

export function HomeScreen() {
  const { overview, mode, outlook, loading } = useHomeProjection();
  // It starts today and runs 72 hours ahead, so like the lead it is read again
  // as time passes, not only when a record or a calendar changes.
  const { data: calendar } = useLoaded<CalendarDay[] | null>(loadDiary, {
    events: [sleepDataChangedEvent, calendarDataChangedEvent],
    expires: true,
    fallback: () => null,
  });
  const medications = useHomeMedications();
  const hasEstimate = overview.status === "estimated";
  const tone = stateTone(overview.state);
  const { data: sourceStatuses } = useLoaded(loadSourceStatuses, {
    events: [sleepDataChangedEvent],
    fallback: () => [],
  });
  const [markedSleepAt, setMarkedSleepAt] = useState("");
  const onQuickLog = useCallback(
    (state: QuickLogState) =>
      setMarkedSleepAt(state.pending && !state.pendingStale ? (state.pendingSince ?? "") : ""),
    [],
  );
  const parts = loading
    ? [{ text: "Reading your records…" }]
    : leadParts(overview, outlook, new Date(), sourceNote(sourceStatuses ?? []), markedSleepAt);

  return (
    <div className="almanac">
      <h1 className="sr-only">Home</h1>
      <section className="home-now" data-state={tone} aria-label="Now">
        <div className="home-lead">
          <p className="lead" aria-live="polite">
            {parts.map((part, index) =>
              "strong" in part && part.strong ? (
                <strong key={index}>{part.text}</strong>
              ) : (
                <Fragment key={index}>{part.text}</Fragment>
              ),
            )}
          </p>
          {hasEstimate && overview.freshness.trusted && overview.forecastNote && (
            <p className="lead-note">{overview.forecastNote}</p>
          )}
          <p className="lead-meta">
            <span className="sync-dot" data-mode={mode} aria-hidden="true" />
            <span>{estimateSourceLabel(mode, hasEstimate)}</span>
            {hasEstimate && overview.freshness.trusted && (
              <span>{overview.freshness.ageLabel}</span>
            )}
            {hasEstimate && <span>Drift {compactDrift(overview.drift.label)}</span>}
            {hasEstimate && <a href="#/rhythm">How this is worked out</a>}
          </p>
        </div>
        {/* The preview records nothing, and a title over nothing says less
            than no title. */}
        {hasDesktopBridge() && (
          <aside className="home-record" aria-label="Record">
            <span className="section-kicker">Record</span>
            <QuickLogBar onState={onQuickLog} />
            <StatusBar />
          </aside>
        )}
      </section>

      {hasEstimate ? (
        <>
          <OutlookPanel data={outlook} />
          <HomeSetupGuide />
          <section className="home-columns" aria-label="Today and the days ahead">
            <NeedsYou />
            <Diary
              days={calendar && diaryDays(calendar, outlook, medications.data ?? null)}
              canAddEvent={hasOwnerEventService()}
            />
            <Doses
              data={medications.data}
              busy={medications.busy}
              available={medications.available}
              onLog={medications.log}
            />
          </section>
          <Notice id="home.estimate">
            <p>
              Estimated from your sleep records, not measured: nothing here reads circadian phase.
            </p>
            <p>
              The model's fit to recent records is rated{" "}
              <strong>{overview.confidence.level}</strong>, but that rating has not ranked forecasts
              reliably. Go by the range and the age of your records.
            </p>
            <p>Kept on this computer, and synced only to your own server if you turn sync on.</p>
          </Notice>
          <HomeSharing freshness={overview.freshness} />
        </>
      ) : loading ? null : overview.status === "unavailable" ? (
        <HomeRecovery />
      ) : (
        <HomeSetup overview={overview} />
      )}
    </div>
  );
}

function HomeRecovery() {
  return (
    <section className="home-recovery" aria-labelledby="recovery-title">
      <h2 id="recovery-title" className="section-title">
        Your rhythm is not available yet
      </h2>
      <p>Your saved records have not been changed. This retries by itself, or try now.</p>
      <div className="page-actions">
        {/* Recovery sits with the failure; the view already refreshes on
            focus, on new records and every minute. */}
        <button className="button primary" type="button" onClick={notifySleepDataChanged}>
          Try again
        </button>
        <a className="button secondary" href="#/data-sources">
          Check Data Sources
        </a>
      </div>
    </section>
  );
}
