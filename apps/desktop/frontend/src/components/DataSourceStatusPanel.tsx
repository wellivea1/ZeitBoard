import type { ReactNode } from "react";
import {
  activityState,
  activityStateLabels,
  neverRecordedHere,
  type ActivityCollection,
  type ActivityState,
} from "../data/activityCollection";
import type { BackendSyncStatus } from "../data/backendSync";
import type { CalendarSource } from "../data/calendar";
import type { SleepSourceSummary, SleepSources } from "../data/sleepEntries";
import { sourceStatusWording, type SourceStatus } from "../data/sourceStatus";
import { Icon } from "./Icon";
import { momentInSentence } from "../utils/relativeTime";

type SourceRowProps = {
  detail: ReactNode;
  icon: "calendar" | "clock" | "sources";
  name: string;
  state?: "available" | "error" | "off";
  status: string;
};

function SourceRow({ detail, icon, name, state = "off", status }: SourceRowProps) {
  return (
    <article className="source-ledger-row">
      <Icon name={icon} />
      <div>
        <h3>{name}</h3>
        {detail && <p>{detail}</p>}
      </div>
      <span className="source-ledger-state" data-state={state}>
        {status}
      </span>
    </article>
  );
}

function sleepDetail(summary: SleepSourceSummary) {
  const changed = [
    summary.corrected > 0 ? `${summary.corrected} corrected` : "",
    summary.suppressed > 0 ? `${summary.suppressed} left out` : "",
  ].filter(Boolean);
  return [`${summary.total} ${summary.total === 1 ? "record" : "records"}`, ...changed].join(" · ");
}

const syncStates: Record<
  BackendSyncStatus["status"],
  { label: string; state: SourceRowProps["state"] }
> = {
  connected: { label: "Connected", state: "available" },
  error: { label: "Needs attention", state: "error" },
  off: { label: "Off", state: "off" },
};

function SyncRow({ status }: { status: BackendSyncStatus }) {
  const lastSync = status.lastSyncAt
    ? `Last in step ${momentInSentence(new Date(status.lastSyncAt), new Date())}`
    : "Not in step yet";
  const shown = syncStates[status.status] ?? syncStates.off;
  return (
    <SourceRow
      icon="sources"
      name="Your phone and other computers"
      detail={status.enabled ? lastSync : <a href="#/settings/devices">Connect one</a>}
      status={shown.label}
      state={shown.state}
    />
  );
}

const activityRowStates: Record<ActivityState, SourceRowProps["state"]> = {
  unavailable: "off",
  off: "off",
  stopped: "error",
  running: "available",
};

// What this computer records of itself, in the state Settings › This computer
// shows. The row once read "Not connected" whatever the setting was.
function ActivityRow({ status }: { status: ActivityCollection | null }) {
  if (!status) {
    return (
      <SourceRow
        icon="sources"
        name="Desktop activity"
        detail="Its status could not be read."
        status={activityStateLabels.unavailable}
      />
    );
  }
  const state = activityState(status);
  const settings = <a href="#/settings/computer">Settings</a>;
  // The count holds whatever was read from Windows' log as well as the polls,
  // and is said whatever the state, as Settings says it.
  const records = `${status.recordCount} ${status.recordCount === 1 ? "record" : "records"} kept.`;
  const kept = status.recordCount > 0 ? ` ${records}` : "";
  const powerLog = status.powerLog;
  const details: Record<ActivityState, ReactNode> = {
    unavailable: status.enabled ? (
      <>
        This system cannot record it. Turn it off in {settings}.{kept}
      </>
    ) : (
      `This system cannot record it.${kept}`
    ),
    off: (
      <>
        <a href="#/settings/computer">Turn it on</a>
        {kept}
      </>
    ),
    // The reason already says what to do; Settings is where to do it.
    stopped: (
      <>
        {status.lastError || "It has stopped."} {records} See {settings}.
      </>
    ),
    running: `${records}${
      powerLog.enabled && powerLog.lastError ? " Windows' log could not be read." : ""
    }`,
  };
  return (
    <SourceRow
      icon="sources"
      name="Desktop activity"
      detail={details[state]}
      status={activityStateLabels[state]}
      state={activityRowStates[state]}
    />
  );
}

// The calendars added, by name. A read that failed says so rather than claim
// there are none.
function CalendarsRow({ sources }: { sources: CalendarSource[] | null }) {
  if (!sources) {
    return (
      <SourceRow
        icon="calendar"
        name="Calendars"
        detail="They could not be read."
        status="Unavailable"
      />
    );
  }
  const imported = sources.filter((source) => source.readOnly);
  return (
    <SourceRow
      icon="calendar"
      name="Calendars"
      detail={imported.length > 0 ? imported.map((source) => source.label).join(" · ") : ""}
      status={imported.length > 0 ? `${imported.length} added` : "None"}
      state={imported.length > 0 ? "available" : "off"}
    />
  );
}

// The nights more than one record describes are listed where the estimator's
// view of the sources is: Rhythm › Sources.
function OverlapNote({ count }: { count: number }) {
  if (count === 0) return null;
  return (
    <p className="diff-note">
      {count === 1
        ? "1 night has more than one record."
        : `${count} nights have more than one record.`}{" "}
      <a href="#/rhythm/sources">See how they are combined</a>
    </p>
  );
}

export function DataSourceStatusPanel({
  sleepSources,
  sourceStatuses = [],
  syncStatus,
  calendarSources,
  activity,
}: {
  /** Undefined while loading, like each row here: it waits rather than claiming none. */
  sleepSources?: SleepSources;
  /** What a phone found when it last checked each source (ADR-0054). */
  sourceStatuses?: SourceStatus[];
  syncStatus?: BackendSyncStatus;
  /** Undefined while loading; null when they could not be read. */
  calendarSources?: CalendarSource[] | null;
  /** Undefined while loading; null when its status could not be read. */
  activity?: ActivityCollection | null;
}) {
  const summaries = sleepSources?.sources ?? [];
  const localUnavailable = sleepSources?.status === "unavailable";
  return (
    <section className="data-source-registry" aria-labelledby="source-registry-title">
      <div className="data-source-section-heading">
        <h2 id="source-registry-title">Connected</h2>
      </div>
      <div className="source-ledger">
        {!sleepSources ? null : summaries.length === 0 ? (
          <SourceRow
            icon="clock"
            name="Sleep records"
            detail={localUnavailable ? sleepSources.message : ""}
            status={localUnavailable ? "Unavailable" : "Empty"}
            state={localUnavailable ? "error" : "off"}
          />
        ) : (
          summaries.map((summary) => (
            <SourceRow
              key={`${summary.source}-${summary.provenance}`}
              icon={summary.source === "Logged by you" ? "clock" : "sources"}
              name={summary.source}
              detail={sleepDetail(summary)}
              status="Available"
              state="available"
            />
          ))
        )}
        {sourceStatuses.map((status) => {
          const wording = sourceStatusWording(status);
          return (
            <SourceRow
              key={status.source}
              icon="sources"
              name={wording.name}
              detail={wording.detail}
              status={wording.label}
              state={wording.state}
            />
          );
        })}
        {syncStatus && <SyncRow status={syncStatus} />}
        {calendarSources !== undefined && <CalendarsRow sources={calendarSources} />}
        {activity !== undefined && !neverRecordedHere(activity) && (
          <ActivityRow status={activity} />
        )}
      </div>
      <OverlapNote count={sleepSources?.overlapCount ?? 0} />
    </section>
  );
}
