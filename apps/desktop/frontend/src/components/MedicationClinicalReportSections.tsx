import { lazy, Suspense } from "react";

import {
  medicationReportExportConfirmation,
  type MedicationClinicalReport,
  type MedicationClinicalReportInput,
} from "../data/medicationReport";
import { axisHour } from "../utils/relativeTime";

const MedicationReportActogram = lazy(() =>
  import("./MedicationClinicalReportPreview").then((module) => ({
    default: module.MedicationReportActogram,
  })),
);
const MedicationReportAssociations = lazy(() =>
  import("./MedicationClinicalReportPreview").then((module) => ({
    default: module.MedicationReportAssociations,
  })),
);
const MedicationReportDrift = lazy(() =>
  import("./MedicationClinicalReportPreview").then((module) => ({
    default: module.MedicationReportDrift,
  })),
);
const MedicationReportSummary = lazy(() =>
  import("./MedicationClinicalReportPreview").then((module) => ({
    default: module.MedicationReportSummary,
  })),
);
const MedicationReportTables = lazy(() =>
  import("./MedicationClinicalReportPreview").then((module) => ({
    default: module.MedicationReportTables,
  })),
);

type UpdateReportInput = (next: Partial<MedicationClinicalReportInput>) => void;

export function MedicationReportControls({
  input,
  busy,
  canGenerate,
  loading,
  hasReport,
  onChange,
  onRecentRange,
  onSubmit,
}: {
  input: MedicationClinicalReportInput;
  busy: boolean;
  canGenerate: boolean;
  loading: boolean;
  hasReport: boolean;
  onChange: UpdateReportInput;
  onRecentRange: (days: 7 | 31) => void;
  onSubmit: () => void;
}) {
  return (
    <form
      className="medication-report-controls"
      aria-label="What the report shows"
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit();
      }}
    >
      <fieldset>
        <legend>Which days</legend>
        <label>
          <span>Days</span>
          <select
            value={input.rangeMode}
            disabled={busy}
            onChange={(event) => onChange({ rangeMode: event.target.value as "custom" | "all" })}
          >
            <option value="custom">Dates I choose</option>
            <option value="all">Everything recorded</option>
          </select>
        </label>
        <div className="medication-report-range-shortcuts" role="group" aria-label="Recent days">
          <span>Recent days</span>
          <div>
            <button
              className="button ghost compact"
              type="button"
              disabled={busy}
              onClick={() => onRecentRange(7)}
            >
              Past 7 days
            </button>
            <button
              className="button ghost compact"
              type="button"
              disabled={busy}
              onClick={() => onRecentRange(31)}
            >
              Past 31 days
            </button>
          </div>
        </div>
        <label>
          <span>From</span>
          <input
            type="date"
            value={input.fromDate}
            disabled={input.rangeMode === "all" || busy}
            onChange={(event) => onChange({ fromDate: event.target.value })}
          />
        </label>
        <label>
          <span>Through</span>
          <input
            type="date"
            value={input.toDate}
            disabled={input.rangeMode === "all" || busy}
            onChange={(event) => onChange({ toDate: event.target.value })}
          />
        </label>
        <label>
          <span>Each row starts at</span>
          <select
            value={input.dayStartHour}
            disabled={busy}
            onChange={(event) => onChange({ dayStartHour: Number(event.target.value) as 12 | 18 })}
          >
            <option value={18}>{axisHour(18)} (recommended)</option>
            <option value={12}>{axisHour(12)}</option>
          </select>
        </label>
        <label>
          <span>Each row shows</span>
          <select
            value={input.orientation}
            disabled={busy}
            onChange={(event) =>
              onChange({
                orientation: event.target.value as MedicationClinicalReportInput["orientation"],
              })
            }
          >
            <option value="24h">One day</option>
            <option value="48h">A day and the next (double plot)</option>
          </select>
        </label>
        <label>
          <span>Time zone</span>
          <input
            value={input.zoneId}
            disabled={busy}
            onChange={(event) => onChange({ zoneId: event.target.value })}
          />
        </label>
      </fieldset>

      <fieldset>
        <legend>What to include</legend>
        <label className="medication-check-row">
          <input
            type="checkbox"
            checked={input.includeMedication}
            disabled={busy}
            onChange={(event) =>
              onChange({
                includeMedication: event.target.checked,
                ...(!event.target.checked
                  ? { includeMedicationLabels: false, includeMedicationNotes: false }
                  : {}),
              })
            }
          />
          <span>Doses, with medications numbered instead of named</span>
        </label>
        <label className="medication-check-row medication-report-private-option">
          <input
            type="checkbox"
            checked={input.includeMedicationLabels}
            disabled={!input.includeMedication || busy}
            onChange={(event) => onChange({ includeMedicationLabels: event.target.checked })}
          />
          <span>The names and strengths of medications</span>
        </label>
        <label className="medication-check-row medication-report-private-option">
          <input
            type="checkbox"
            checked={input.includeMedicationNotes}
            disabled={!input.includeMedication || busy}
            onChange={(event) => onChange({ includeMedicationNotes: event.target.checked })}
          />
          <span>My notes on doses</span>
        </label>
        <label className="medication-check-row">
          <input
            type="checkbox"
            checked={input.includeRhythmContext}
            disabled={busy}
            onChange={(event) =>
              onChange({
                includeRhythmContext: event.target.checked,
                ...(!event.target.checked ? { includeRhythmContextNotes: false } : {}),
              })
            }
          />
          <span>Disruptions: travel, illness, broken sleep, having to be up</span>
        </label>
        <label className="medication-check-row medication-report-private-option">
          <input
            type="checkbox"
            checked={input.includeRhythmContextNotes}
            disabled={!input.includeRhythmContext || busy}
            onChange={(event) => onChange({ includeRhythmContextNotes: event.target.checked })}
          />
          <span>My notes on disruptions</span>
        </label>
        <label className="medication-check-row">
          <input
            type="checkbox"
            checked={input.includeForecast}
            disabled={busy}
            onChange={(event) => onChange({ includeForecast: event.target.checked })}
          />
          <span>The forecast</span>
        </label>
      </fieldset>

      <div className="medication-report-control-actions">
        <p>
          Diagnoses, places and your clinician's instructions are never included. Nothing is sent
          anywhere.
        </p>
        <button className="button primary compact" type="submit" disabled={!canGenerate}>
          {loading ? "Making it…" : hasReport ? "Update the preview" : "Make the preview"}
        </button>
      </div>
    </form>
  );
}

export function MedicationReportPreviewBody({
  report,
  stale,
  loading,
  exporting,
  exportOpen,
  confirmation,
  onOpenExport,
  onCancelExport,
  onConfirmationChange,
  onExport,
}: {
  report: MedicationClinicalReport;
  stale: boolean;
  loading: boolean;
  exporting: boolean;
  exportOpen: boolean;
  confirmation: string;
  onOpenExport: () => void;
  onCancelExport: () => void;
  onConfirmationChange: (value: string) => void;
  onExport: (mode: "print" | "save" | "png") => void;
}) {
  return (
    <div className="medication-report-preview" aria-busy={loading || undefined}>
      <Suspense
        fallback={
          <div className="panel empty-state" role="status">
            Loading…
          </div>
        }
      >
        <MedicationReportSummary report={report} stale={stale} />
        <div className="medication-report-visuals">
          <MedicationReportActogram
            key={`${report.generatedAt}-${report.range.fromDate}-${report.range.toDate}-${report.summary.calendarRows}-${report.summary.observedSleepSegments}-${report.summary.medicationEvents}`}
            report={report}
          />
          <MedicationReportDrift report={report} />
        </div>
        <MedicationReportTables report={report} />
        <MedicationReportAssociations report={report} />
      </Suspense>

      <section className="medication-report-provenance" aria-labelledby="provenance-title">
        <h3 id="provenance-title">How to read this</h3>
        <ul>
          {report.provenance.map((item) => (
            <li key={item}>{item}</li>
          ))}
        </ul>
        <p>{report.notice}</p>
      </section>

      <section className="medication-report-export" aria-labelledby="report-export-title">
        <div>
          <h3 id="report-export-title">Print or save it</h3>
          <p>
            Print it, or choose Save as PDF in the print window. You can also save it as a web page
            to print later, or save the chart alone as a picture. Each shows what the preview shows.
          </p>
        </div>
        {!exportOpen ? (
          <button
            className="button secondary compact"
            type="button"
            disabled={stale || loading}
            onClick={onOpenExport}
          >
            Print or save…
          </button>
        ) : (
          <div className="medication-report-export-confirmation">
            <label>
              <span>Type {medicationReportExportConfirmation} to print or save it</span>
              <input
                value={confirmation}
                autoComplete="off"
                disabled={exporting}
                onChange={(event) => onConfirmationChange(event.target.value)}
              />
            </label>
            <div>
              <button
                className="button ghost compact"
                type="button"
                disabled={exporting}
                onClick={onCancelExport}
              >
                Cancel
              </button>
              <button
                className="button secondary compact"
                type="button"
                disabled={exporting || stale || confirmation !== medicationReportExportConfirmation}
                onClick={() => onExport("png")}
              >
                Save the chart as a picture
              </button>
              <button
                className="button secondary compact"
                type="button"
                disabled={exporting || stale || confirmation !== medicationReportExportConfirmation}
                onClick={() => onExport("save")}
              >
                Save as a web page
              </button>
              <button
                className="button primary compact"
                type="button"
                disabled={exporting || stale || confirmation !== medicationReportExportConfirmation}
                onClick={() => onExport("print")}
              >
                {exporting ? "Preparing…" : "Print or save as PDF"}
              </button>
            </div>
          </div>
        )}
      </section>
    </div>
  );
}
