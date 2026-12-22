import { useState } from "react";
import { Notice } from "./Notice";
import { downloadBlankSleepLog } from "../data/blankSleepLog";

import {
  downloadTranscriptionTemplate,
  hasNativeSleepImport,
  importSleepData,
  importNativeSleepData,
  previewSleepImport,
  previewNativeSleepImport,
  type SleepImportInput,
  type SleepImportReport,
  type SleepImportRow,
} from "../data/sleepImport";
import { notifySleepDataChanged } from "../data/sleepDataEvents";
import { unreadableAnswer } from "../data/wailsBridge";
import { zoneWords } from "../utils/civilTime";

const maxImportBytes = 8 * 1024 * 1024;
const importRowsPerPage = 100;

const resultWords: Record<SleepImportRow["status"], string> = {
  ready: "Ready",
  duplicate: "Already here",
  invalid: "Needs fixing",
  imported: "Imported",
};

const kindWords: Record<string, string> = { principal: "Main sleep", nap: "Nap" };

type ImportSelection =
  | { kind: "browser"; input: SleepImportInput }
  | { kind: "native"; importToken: string };

function ImportCounts({ report }: { report: SleepImportReport }) {
  return (
    <dl className="sleep-import-counts" aria-label="What the file holds">
      <div>
        <dt>Rows</dt>
        <dd>{report.totalRows}</dd>
      </div>
      <div>
        <dt>Ready to import</dt>
        <dd>{report.readyRows}</dd>
      </div>
      <div>
        <dt>Already here</dt>
        <dd>{report.duplicateRows}</dd>
      </div>
      <div>
        <dt>Need fixing</dt>
        <dd>{report.invalidRows}</dd>
      </div>
      {report.importedRows > 0 && (
        <div>
          <dt>Imported</dt>
          <dd>{report.importedRows}</dd>
        </div>
      )}
    </dl>
  );
}

function RowResult({ row }: { row: SleepImportRow }) {
  return (
    <tr data-status={row.status}>
      <td>{row.rowNumber}</td>
      <td>
        <strong>{row.sourceRecordId || "No source_record_id"}</strong>
      </td>
      <td>
        {row.startLabel && row.endLabel
          ? `${row.startLabel} to ${row.endLabel}`
          : "No times that can be read"}
        {row.zoneId && <small>{zoneWords(row.zoneId)}</small>}
      </td>
      <td>{kindWords[row.classification ?? ""] ?? "-"}</td>
      <td>
        <span className={`import-row-status ${row.status}`}>{resultWords[row.status]}</span>
        {row.statusDetail && <small>{row.statusDetail}</small>}
        {row.errors.length > 0 && (
          <ul>
            {row.errors.map((error) => (
              <li key={error}>{error}</li>
            ))}
          </ul>
        )}
      </td>
    </tr>
  );
}

function ImportResults({ report }: { report: SleepImportReport }) {
  const [page, setPage] = useState(0);
  const pageCount = Math.max(1, Math.ceil(report.rows.length / importRowsPerPage));
  const currentPage = Math.min(page, pageCount - 1);
  const firstRow = currentPage * importRowsPerPage;
  const visibleRows = report.rows.slice(firstRow, firstRow + importRowsPerPage);

  return (
    <div className="sleep-import-results">
      <ImportCounts report={report} />
      {report.errors.length > 0 && (
        <div className="sleep-import-document-errors" role="alert">
          <strong>Problems with the file</strong>
          <ul>
            {report.errors.map((error) => (
              <li key={error}>{error}</li>
            ))}
          </ul>
        </div>
      )}
      {report.rows.length > 0 && (
        <details open={report.invalidRows > 0} className="sleep-import-row-details">
          <summary>See each of the {report.totalRows} rows</summary>
          {report.rows.length > importRowsPerPage && (
            <div className="sleep-import-pagination" aria-label="Pages of rows">
              <span>
                Rows {firstRow + 1}-{Math.min(firstRow + importRowsPerPage, report.rows.length)} of{" "}
                {report.rows.length}
              </span>
              <button
                className="button secondary"
                type="button"
                disabled={currentPage === 0}
                onClick={() => setPage((value) => Math.max(0, value - 1))}
              >
                Previous rows
              </button>
              <button
                className="button secondary"
                type="button"
                disabled={currentPage >= pageCount - 1}
                onClick={() => setPage((value) => Math.min(pageCount - 1, value + 1))}
              >
                Next rows
              </button>
            </div>
          )}
          <div className="sleep-import-table-scroll">
            <table className="sleep-import-table">
              <thead>
                <tr>
                  <th scope="col">Row</th>
                  <th scope="col">Record</th>
                  <th scope="col">Sleep</th>
                  <th scope="col">Kind</th>
                  <th scope="col">Result</th>
                </tr>
              </thead>
              <tbody>
                {visibleRows.map((row) => (
                  <RowResult
                    key={`${row.rowNumber}-${row.sourceRecordId || "missing"}`}
                    row={row}
                  />
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </div>
  );
}

export function SleepImportPanel({
  onImported,
}: {
  /** Views listening for sleep changes need not pass this: an import announces itself. */
  onImported?: () => Promise<void>;
}) {
  const nativeImportAvailable = hasNativeSleepImport();
  const [selection, setSelection] = useState<ImportSelection | null>(null);
  const [report, setReport] = useState<SleepImportReport | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const chooseFile = async (file: File | undefined) => {
    setSelection(null);
    setReport(null);
    setError("");
    if (!file) return;
    if (file.size > maxImportBytes) {
      setError("That file is larger than 8 MB, more than ZeitBoard imports at once.");
      return;
    }
    setBusy(true);
    try {
      const selected = { fileName: file.name, contents: await file.text() };
      setSelection({ kind: "browser", input: selected });
      setReport(await previewSleepImport(selected));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "That file could not be read.");
      setSelection(null);
    } finally {
      setBusy(false);
    }
  };

  const chooseNativeFile = async () => {
    setSelection(null);
    setReport(null);
    setError("");
    setBusy(true);
    try {
      const selected = await previewNativeSleepImport();
      if (selected.canceled) return;
      if (!selected.importToken) throw new Error(unreadableAnswer);
      setSelection({ kind: "native", importToken: selected.importToken });
      setReport(selected);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "That file could not be read.");
    } finally {
      setBusy(false);
    }
  };

  const commit = async () => {
    if (!selection || !report?.canImport) return;
    setBusy(true);
    setError("");
    try {
      const committed =
        selection.kind === "native"
          ? await importNativeSleepData(selection.importToken)
          : await importSleepData(selection.input);
      setSelection(null);
      setReport(committed);
      if (committed.importedRows > 0) {
        notifySleepDataChanged();
        await onImported?.();
      }
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "The sleep could not be imported. Try again.",
      );
      if (selection.kind === "native") setSelection(null);
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="sleep-import-panel" aria-labelledby="sleep-import-title">
      <div className="data-source-section-heading sleep-import-heading">
        <h2 id="sleep-import-title">Import sleep</h2>
      </div>
      <Notice id="import.how">
        <p>
          A JSON or CSV file in ZeitBoard&apos;s format. You see what it holds before anything is
          saved, and nothing is imported while any row needs fixing.
        </p>
        <p>
          To bring in a paper chart, copy it into the CSV template. In each row, change{" "}
          <code>needs_review</code> to <code>confirmed_sleep</code>, or to{" "}
          <code>confirmed_no_observation</code> for a night with nothing written.
        </p>
      </Notice>
      <div className="sleep-import-controls">
        {nativeImportAvailable ? (
          <button
            className="button secondary"
            type="button"
            disabled={busy}
            onClick={() => void chooseNativeFile()}
          >
            Choose a file
          </button>
        ) : (
          <label className="sleep-import-picker">
            A file of sleep
            <input
              type="file"
              accept=".json,.csv,application/json,text/csv"
              disabled={busy}
              onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = "";
                void chooseFile(file);
              }}
            />
          </label>
        )}
        <button
          className="button secondary"
          type="button"
          disabled={busy}
          onClick={downloadTranscriptionTemplate}
        >
          Download CSV template
        </button>
        <button
          className="button secondary"
          type="button"
          disabled={busy}
          onClick={downloadBlankSleepLog}
        >
          Download blank sleep log
        </button>
        <button
          className="button primary"
          type="button"
          disabled={busy || !selection || !report?.canImport}
          onClick={() => void commit()}
        >
          {busy
            ? "Checking…"
            : report
              ? `Import ${report.readyRows} ${report.readyRows === 1 ? "record" : "records"}`
              : "Import"}
        </button>
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {report && (
        <>
          <p className="form-status" role="status" aria-live="polite">
            {report.message}
          </p>
          <ImportResults
            key={`${report.fileName}-${String(report.dryRun)}-${report.importedRows}`}
            report={report}
          />
        </>
      )}
    </section>
  );
}
