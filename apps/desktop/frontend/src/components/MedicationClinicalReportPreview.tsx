import { Fragment, useMemo, useState } from "react";

import type {
  MedicationClinicalActogramRow,
  MedicationClinicalAnnotationKind,
  MedicationClinicalDriftPoint,
  MedicationClinicalReport,
  MedicationClinicalSleepKind,
} from "../data/medicationReport";
import { appLocale } from "../utils/appLocale";

const rowsPerPage = 31;
const driftVisualPointLimit = 180;
const evidenceRowsPerPage = 100;

function sampleIndexed<T>(items: T[], limit: number): Array<{ item: T; index: number }> {
  if (items.length <= limit) return items.map((item, index) => ({ item, index }));
  const lastIndex = items.length - 1;
  return Array.from({ length: limit }, (_, sampleIndex) => {
    const index = Math.round((sampleIndex * lastIndex) / (limit - 1));
    return { item: items[index] as T, index };
  });
}

function annotationSymbol(kind: MedicationClinicalAnnotationKind): string {
  switch (kind) {
    case "medication_taken":
      return "T";
    case "medication_skipped":
      return "S";
    case "medication_start":
      return "M";
    default:
      return "D";
  }
}

function isSleepKind(kind: string): kind is MedicationClinicalSleepKind {
  return kind === "forecast" || kind.startsWith("sleep_");
}

function sleepKindLabel(kind: MedicationClinicalSleepKind): string {
  switch (kind) {
    case "sleep_observed":
      return "Recorded sleep";
    case "sleep_inferred":
      return "Sleep from device activity";
    case "sleep_nap":
      return "Nap";
    case "forecast":
      return "Likely sleep";
  }
}

function monthLabel(civilDate: string): string {
  return new Intl.DateTimeFormat(appLocale, {
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(`${civilDate}T12:00:00Z`));
}

export function MedicationReportActogram({ report }: { report: MedicationClinicalReport }) {
  const [page, setPage] = useState(0);
  const pageCount = Math.max(1, Math.ceil(report.actogram.rows.length / rowsPerPage));
  const safePage = Math.min(page, pageCount - 1);
  const start = safePage * rowsPerPage;
  const rows = report.actogram.rows.slice(start, start + rowsPerPage);

  return (
    <section className="medication-report-figure" aria-labelledby="clinical-actogram-title">
      <header className="medication-report-subheading">
        <div>
          <p className="section-kicker">Actogram</p>
          <h3 id="clinical-actogram-title">Sleep, doses and disruptions</h3>
        </div>
        <span>
          Each row runs {report.range.dayStartLabel}
          {report.actogram.orientation === "48h" && ", and shows two days"}
        </span>
      </header>

      <p className="medication-report-figure-summary">{report.actogram.summary}</p>
      <div
        className="clinical-actogram"
        data-orientation={report.actogram.orientation}
        role="img"
        aria-label={report.actogram.summary}
      >
        <div className="clinical-actogram-axis" aria-hidden="true">
          <span />
          {/* Each hour sits over its rule: the labels span the row edge to edge. */}
          <div className="clinical-actogram-ticks">
            {report.actogram.axisLabels.map((label, index, labels) => (
              <span
                key={`${label}-${index}`}
                style={{ left: `${(index / (labels.length - 1)) * 100}%` }}
              >
                {label}
              </span>
            ))}
          </div>
        </div>
        {rows.map((row, index) => (
          <Fragment key={row.civilDate}>
            {(row.monthLabel || index === 0) && (
              <div className="clinical-actogram-month">
                <span>{row.monthLabel || monthLabel(row.civilDate)}</span>
              </div>
            )}
            <ClinicalActogramRow row={row} />
          </Fragment>
        ))}
      </div>

      <div className="medication-report-legend" aria-label="What the marks mean">
        {report.actogram.legend.map((item) => (
          <span key={item.kind}>
            {/* Each mark as the chart draws it. */}
            {isSleepKind(item.kind) ? (
              <i className="clinical-sleep-segment" data-kind={item.kind} aria-hidden="true" />
            ) : (
              <i className="clinical-annotation" data-kind={item.kind} aria-hidden="true">
                {annotationSymbol(item.kind)}
              </i>
            )}
            {item.label}
          </span>
        ))}
      </div>

      {pageCount > 1 && (
        <nav className="medication-report-pagination" aria-label="Pages of the chart">
          <button
            className="button ghost compact"
            type="button"
            disabled={safePage === 0}
            onClick={() => setPage((current) => Math.max(0, current - 1))}
          >
            Previous 31 days
          </button>
          <span>
            Days {start + 1}-{start + rows.length} of {report.actogram.rows.length}
          </span>
          <button
            className="button ghost compact"
            type="button"
            disabled={safePage === pageCount - 1}
            onClick={() => setPage((current) => Math.min(pageCount - 1, current + 1))}
          >
            Next 31 days
          </button>
        </nav>
      )}

      <table className="sr-table">
        <caption>
          The chart as text, days {start + 1} to {start + rows.length}
        </caption>
        <thead>
          <tr>
            <th>Date</th>
            <th>Sleep</th>
            <th>Doses and disruptions</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.civilDate}>
              <td>{row.dayLabel}</td>
              <td>
                {row.noData
                  ? "No recorded sleep"
                  : row.sleep.length === 0
                    ? "Not yet"
                    : row.sleep
                        .filter((segment) => !segment.repeat)
                        .map(
                          (segment) =>
                            `${sleepKindLabel(segment.kind)}, ${segment.startLabel} to ${segment.wakeLabel}, ${segment.durationLabel}`,
                        )
                        .join("; ")}
              </td>
              <td>
                {row.annotations.every((annotation) => annotation.repeat)
                  ? "None"
                  : row.annotations
                      .filter((annotation) => !annotation.repeat)
                      .map((annotation) =>
                        [annotation.label, annotation.atLabel, annotation.detail]
                          .filter(Boolean)
                          .join(", "),
                      )
                      .join("; ")}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

function ClinicalActogramRow({ row }: { row: MedicationClinicalActogramRow }) {
  return (
    <div
      className="clinical-actogram-row"
      data-weekend={row.weekend || undefined}
      data-month={Boolean(row.monthLabel) || undefined}
    >
      <span className="clinical-actogram-date">{row.dayLabel}</span>
      <div className="clinical-actogram-track">
        {row.noData && <span className="clinical-actogram-gap">None recorded</span>}
        {row.sleep.map((segment, index) => (
          <span
            className="clinical-sleep-segment"
            data-kind={segment.kind}
            style={{ left: `${segment.startPercent}%`, width: `${segment.widthPercent}%` }}
            title={`${sleepKindLabel(segment.kind)}: ${segment.startLabel} to ${segment.wakeLabel}`}
            key={`${segment.kind}-${segment.startLabel}-${index}`}
          />
        ))}
        {row.annotations.map((annotation, index) => (
          <span
            className="clinical-annotation"
            data-kind={annotation.kind}
            style={{ left: `${annotation.positionPercent}%` }}
            title={`${annotation.label}, ${annotation.atLabel}${annotation.detail ? `, ${annotation.detail}` : ""}`}
            key={`${annotation.kind}-${annotation.atLabel}-${index}`}
          >
            {annotationSymbol(annotation.kind)}
          </span>
        ))}
      </div>
    </div>
  );
}

function driftX(index: number, count: number): number {
  return count < 2 ? 50 : 2 + (index / (count - 1)) * 96;
}

function driftY(value: number, minimum: number, maximum: number): number {
  const span = Math.max(1, maximum - minimum);
  return 96 - ((value - minimum) / span) * 92;
}

export function MedicationReportDrift({ report }: { report: MedicationClinicalReport }) {
  const points = report.drift.points;
  const [pointPage, setPointPage] = useState(0);
  const pointPageCount = Math.max(1, Math.ceil(points.length / evidenceRowsPerPage));
  const safePointPage = Math.min(pointPage, pointPageCount - 1);
  const firstPoint = safePointPage * evidenceRowsPerPage;
  const visiblePoints = points.slice(firstPoint, firstPoint + evidenceRowsPerPage);
  const visualPoints = useMemo(() => sampleIndexed(points, driftVisualPointLimit), [points]);
  const band = useMemo(() => {
    if (visualPoints.length === 0) return "";
    const upper = visualPoints.map(
      ({ item: point, index }) =>
        `${driftX(index, points.length)},${driftY(point.bandHighHour, report.drift.yMinHour, report.drift.yMaxHour)}`,
    );
    const lower = [...visualPoints]
      .reverse()
      .map(
        ({ item: point, index }) =>
          `${driftX(index, points.length)},${driftY(point.bandLowHour, report.drift.yMinHour, report.drift.yMaxHour)}`,
      );
    return [...upper, ...lower].join(" ");
  }, [points.length, report.drift.yMaxHour, report.drift.yMinHour, visualPoints]);
  const fit = visualPoints
    .map(
      ({ item: point, index }) =>
        `${driftX(index, points.length)},${driftY(point.fitHour, report.drift.yMinHour, report.drift.yMaxHour)}`,
    )
    .join(" ");

  return (
    <section className="medication-report-figure" aria-labelledby="clinical-drift-title">
      <header className="medication-report-subheading">
        <div>
          <p className="section-kicker">Drift</p>
          <h3 id="clinical-drift-title">Sleep-onset drift</h3>
        </div>
        <span>{report.drift.slopeLabel}</span>
      </header>
      <p className="medication-report-figure-summary">{report.drift.summary}</p>
      {points.length > 0 ? (
        <div className="clinical-drift-plot" role="img" aria-label={report.drift.summary}>
          <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
            <line x1="0" x2="100" y1="50" y2="50" className="clinical-drift-grid" />
            <polygon points={band} className="clinical-drift-band" />
            <polyline
              points={fit}
              className="clinical-drift-fit"
              vectorEffect="non-scaling-stroke"
            />
            {visualPoints.map(({ item: point, index }) => (
              // A line of no length with a round cap stays a circle where the
              // chart is stretched to its width, as on the Rhythm screen.
              <line
                x1={driftX(index, points.length)}
                x2={driftX(index, points.length)}
                y1={driftY(point.onsetHour, report.drift.yMinHour, report.drift.yMaxHour)}
                y2={driftY(point.onsetHour, report.drift.yMinHour, report.drift.yMaxHour)}
                className="clinical-drift-point"
                vectorEffect="non-scaling-stroke"
                key={point.id}
              />
            ))}
          </svg>
          <div className="clinical-drift-axis" aria-hidden="true">
            <span>{points[0]?.day}</span>
            <span>{points.at(-1)?.day}</span>
          </div>
        </div>
      ) : (
        <p className="medication-report-empty">
          There are too few nights in these days to draw a trend.
        </p>
      )}
      {pointPageCount > 1 && (
        <nav className="medication-report-pagination" aria-label="Pages of nights">
          <button
            className="button ghost compact"
            type="button"
            disabled={safePointPage === 0}
            onClick={() => setPointPage((page) => Math.max(0, page - 1))}
          >
            Earlier nights
          </button>
          <span>
            Nights {firstPoint + 1}-{Math.min(firstPoint + evidenceRowsPerPage, points.length)} of{" "}
            {points.length}
          </span>
          <button
            className="button ghost compact"
            type="button"
            disabled={safePointPage === pointPageCount - 1}
            onClick={() => setPointPage((page) => Math.min(pointPageCount - 1, page + 1))}
          >
            Later nights
          </button>
        </nav>
      )}
      <table className="sr-table">
        <caption>
          {visiblePoints.length === 0
            ? "When sleep began"
            : `When sleep began, nights ${firstPoint + 1} to ${firstPoint + visiblePoints.length}`}
        </caption>
        <thead>
          <tr>
            <th>Date</th>
            <th>Sleep began</th>
            <th>Source</th>
          </tr>
        </thead>
        <tbody>
          {visiblePoints.map((point: MedicationClinicalDriftPoint) => (
            <tr key={point.id}>
              <td>{point.day}</td>
              <td>{point.onsetLabel}</td>
              <td>{point.source}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

export function MedicationReportTables({ report }: { report: MedicationClinicalReport }) {
  const [eventPage, setEventPage] = useState(0);
  const eventPageCount = Math.max(1, Math.ceil(report.events.length / evidenceRowsPerPage));
  const safeEventPage = Math.min(eventPage, eventPageCount - 1);
  const firstEvent = safeEventPage * evidenceRowsPerPage;
  const visibleEvents = report.events.slice(firstEvent, firstEvent + evidenceRowsPerPage);

  return (
    <div className="medication-report-tables">
      <section aria-labelledby="adherence-summary-title">
        <header className="medication-report-subheading">
          <div>
            <p className="section-kicker">As recorded</p>
            <h3 id="adherence-summary-title">Doses taken and skipped</h3>
          </div>
          <span>{report.summary.recordedScheduled} scheduled doses recorded</span>
        </header>
        <p className="medication-report-figure-summary">
          A dose nobody recorded is not counted as missed. Doses left out are not counted.
        </p>
        {report.adherence.length > 0 ? (
          <div className="medication-report-table-wrap">
            <table className="medication-report-table">
              <thead>
                <tr>
                  <th>Medication</th>
                  <th>Scheduled doses recorded</th>
                  <th>Taken</th>
                  <th>Skipped</th>
                  <th>As needed</th>
                </tr>
              </thead>
              <tbody>
                {report.adherence.map((item, index) => (
                  <tr key={`${item.medicationLabel}-${index}`}>
                    <th scope="row">{item.medicationLabel}</th>
                    <td>{item.recordedScheduled}</td>
                    <td>{item.taken}</td>
                    <td>{item.skipped}</td>
                    <td>{item.asNeeded}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p className="medication-report-empty">No doses in this report.</p>
        )}
      </section>

      <section aria-labelledby="medication-event-table-title">
        <header className="medication-report-subheading">
          <div>
            <p className="section-kicker">As recorded</p>
            <h3 id="medication-event-table-title">Each dose</h3>
          </div>
          <span>{report.events.length} doses</span>
        </header>
        {report.events.length > 0 ? (
          <>
            {eventPageCount > 1 && (
              <nav className="medication-report-pagination" aria-label="Pages of doses">
                <button
                  className="button ghost compact"
                  type="button"
                  disabled={safeEventPage === 0}
                  onClick={() => setEventPage((page) => Math.max(0, page - 1))}
                >
                  Earlier doses
                </button>
                <span>
                  Doses {firstEvent + 1}-
                  {Math.min(firstEvent + evidenceRowsPerPage, report.events.length)} of{" "}
                  {report.events.length}
                </span>
                <button
                  className="button ghost compact"
                  type="button"
                  disabled={safeEventPage === eventPageCount - 1}
                  onClick={() => setEventPage((page) => Math.min(eventPageCount - 1, page + 1))}
                >
                  Later doses
                </button>
              </nav>
            )}
            <div className="medication-report-table-wrap">
              <table className="medication-report-table">
                <thead>
                  <tr>
                    <th>Time</th>
                    <th>Medication</th>
                    <th>Status</th>
                    <th>Schedule</th>
                    <th>Beside sleep</th>
                  </tr>
                </thead>
                <tbody>
                  {visibleEvents.map((event, index) => (
                    <tr key={`${event.civilTime}-${event.medicationLabel}-${index}`}>
                      <td>{event.civilTime}</td>
                      <td>{event.medicationLabel}</td>
                      <td>{event.status}</td>
                      <td>{event.scheduleContext}</td>
                      <td>
                        {event.wakeContext}; {event.sleepContext}
                        {event.note && <small>{event.note}</small>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        ) : (
          <p className="medication-report-empty">No doses in this report.</p>
        )}
      </section>
    </div>
  );
}

export function MedicationReportAssociations({ report }: { report: MedicationClinicalReport }) {
  if (report.associations.length === 0) return null;
  return (
    <section className="medication-report-associations" aria-labelledby="association-title">
      <header className="medication-report-subheading">
        <div>
          <p className="section-kicker">Before and after</p>
          <h3 id="association-title">Sleep around the start of a medication</h3>
        </div>
        <span>Does not show a cause</span>
      </header>
      {report.associations.map((association, index) => (
        <article key={`${association.medicationLabel}-${association.startedLabel}-${index}`}>
          <h4>{association.medicationLabel}</h4>
          <p>
            Started {association.startedLabel}. {association.message}
          </p>
          <dl>
            <div>
              <dt>Before</dt>
              <dd>
                {association.before.slopeLabel}, over {association.before.episodeCount} nights
              </dd>
            </div>
            <div>
              <dt>After</dt>
              <dd>
                {association.after.slopeLabel}, over {association.after.episodeCount} nights
              </dd>
            </div>
          </dl>
          {association.context.length > 0 && (
            <div className="medication-report-context">
              <strong>Disruptions in the same weeks</strong>
              <ul>
                {association.context.map((context, index) => (
                  <li key={`${context.kindLabel}-${context.rangeLabel}-${index}`}>
                    {context.kindLabel}: {context.timingLabel}, {context.rangeLabel}
                    {context.note ? `; ${context.note}` : ""}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </article>
      ))}
    </section>
  );
}

export function MedicationReportSummary({
  report,
  stale,
}: {
  report: MedicationClinicalReport;
  stale: boolean;
}) {
  return (
    <>
      <div className="medication-report-status" data-status={report.status}>
        <div>
          <strong>{stale ? "You changed what the report shows" : report.message}</strong>
          <span>
            {stale
              ? "Update the preview before you print or save it."
              : `${report.range.label}, made on ${report.generatedLabel}`}
          </span>
        </div>
      </div>
      <dl className="medication-report-metrics">
        <div>
          <dt>Days</dt>
          <dd>{report.summary.calendarRows}</dd>
        </div>
        <div>
          <dt>Recorded sleeps</dt>
          <dd>{report.summary.observedSleepSegments}</dd>
        </div>
        <div>
          <dt>Days with none</dt>
          <dd>{report.summary.noDataRows}</dd>
        </div>
        <div>
          <dt>Doses</dt>
          <dd>{report.summary.medicationEvents}</dd>
        </div>
        <div>
          <dt>Doses left out</dt>
          <dd>{report.summary.excludedEvents}</dd>
        </div>
        <div>
          <dt>Disruptions</dt>
          <dd>{report.summary.rhythmContextMarkers}</dd>
        </div>
      </dl>
      <div className="medication-report-redactions">
        <strong>Left out of this report</strong>
        <ul>
          {report.redactions.map((redaction) => (
            <li key={redaction}>{redaction}</li>
          ))}
        </ul>
      </div>
    </>
  );
}
