import { useEffect, useRef, useState, type ChangeEvent } from "react";
import { CalendarAccountForm } from "./CalendarAccountForm";
import {
  importCalDAVCalendar,
  importCalendarFile,
  previewCalDAVCalendar,
  previewCalendarFile,
  previewCalendarSubscription,
  subscribeCalendar,
  type CalendarImportReport,
} from "../data/calendar";

const maxCalendarFileBytes = 8 << 20;

function ImportReport({ report }: { report: CalendarImportReport }) {
  return (
    <section className="calendar-import-report" aria-live="polite">
      <header>
        <strong>{report.message}</strong>
        <span>{report.coverageLabel}</span>
      </header>
      <dl>
        <div>
          <dt>Events</dt>
          <dd>{report.eventCount}</dd>
        </div>
        <div>
          <dt>Busy</dt>
          <dd>{report.busyCount}</dd>
        </div>
        <div>
          <dt>All day</dt>
          <dd>{report.allDayCount}</dd>
        </div>
      </dl>
      {report.events.length > 0 && (
        <div className="calendar-import-preview-list">
          {report.events.slice(0, 6).map((event) => (
            <div key={event.eventId}>
              <strong>{event.title}</strong>
              <span>
                {event.allDay ? "All day" : event.startLabel} - {event.busy ? "busy" : "available"}
              </span>
            </div>
          ))}
          {(report.previewTruncated || report.events.length > 6) && (
            <small>Showing the first few. Importing uses the whole calendar.</small>
          )}
        </div>
      )}
    </section>
  );
}

interface CalendarFileSelection {
  fileName: string;
  contents: string;
}

function CalendarFileForm({
  available,
  busy,
  file,
  report,
  onChoose,
  onRun,
}: {
  available: boolean;
  busy: boolean;
  file: CalendarFileSelection | null;
  report: CalendarImportReport | null;
  onChoose: (event: ChangeEvent<HTMLInputElement>) => void;
  onRun: (commit: boolean) => void;
}) {
  return (
    <div className="calendar-import-form" role="tabpanel">
      <label>
        <span>Calendar file (.ics)</span>
        <input
          type="file"
          accept=".ics,text/calendar"
          disabled={!available || busy}
          onChange={onChoose}
        />
      </label>
      {file && <small>{file.fileName} · stays on this computer</small>}
      <div className="calendar-import-actions">
        <button
          className="button secondary compact"
          type="button"
          disabled={!available || !file || busy}
          onClick={() => onRun(false)}
        >
          {busy ? "Reading…" : "Preview"}
        </button>
        <button
          className="button primary compact"
          type="button"
          disabled={
            !available || !file || busy || !report || report.imported || report.kind !== "ics"
          }
          onClick={() => onRun(true)}
        >
          Import
        </button>
      </div>
    </div>
  );
}

interface CalDAVFields {
  endpoint: string;
  label: string;
  username: string;
  password: string;
}

function CalDAVForm({
  available,
  busy,
  fields,
  report,
  onChange,
  onRun,
}: {
  available: boolean;
  busy: boolean;
  fields: CalDAVFields;
  report: CalendarImportReport | null;
  onChange: (field: keyof CalDAVFields, value: string) => void;
  onRun: (commit: boolean) => void;
}) {
  const canRequest = available && Boolean(fields.endpoint.trim()) && !busy;
  return (
    <div className="calendar-import-form" role="tabpanel">
      <label>
        <span>Calendar address</span>
        <input
          type="url"
          value={fields.endpoint}
          placeholder="https://calendar.example/dav/user/calendar/"
          disabled={!available || busy}
          onChange={(event) => onChange("endpoint", event.currentTarget.value)}
        />
      </label>
      <label>
        <span>Name</span>
        <input
          value={fields.label}
          placeholder="Personal calendar"
          disabled={!available || busy}
          onChange={(event) => onChange("label", event.currentTarget.value)}
        />
      </label>
      <div className="calendar-credential-row">
        <label>
          <span>Username</span>
          <input
            autoComplete="username"
            value={fields.username}
            disabled={!available || busy}
            onChange={(event) => onChange("username", event.currentTarget.value)}
          />
        </label>
        <label>
          <span>Password</span>
          <input
            type="password"
            autoComplete="current-password"
            value={fields.password}
            disabled={!available || busy}
            onChange={(event) => onChange("password", event.currentTarget.value)}
          />
        </label>
      </div>
      <small>Used for this request only, then cleared. It is never stored.</small>
      <div className="calendar-import-actions">
        <button
          className="button secondary compact"
          type="button"
          disabled={!canRequest}
          onClick={() => onRun(false)}
        >
          {busy ? "Connecting…" : "Preview"}
        </button>
        <button
          className="button primary compact"
          type="button"
          disabled={!canRequest || !report || report.imported || report.kind !== "caldav"}
          onClick={() => onRun(true)}
        >
          Import
        </button>
      </div>
    </div>
  );
}

// A calendar by the private address its provider publishes (ADR-0062). The
// address is a secret: it is kept on this computer, shown by host alone, and
// fetched every hour.
function SubscriptionForm({
  available,
  busy,
  report,
  onBusy,
  onReport,
  onError,
  onChanged,
}: {
  available: boolean;
  busy: boolean;
  report: CalendarImportReport | null;
  onBusy: (busy: boolean) => void;
  onReport: (report: CalendarImportReport | null) => void;
  onError: (message: string) => void;
  onChanged: () => void;
}) {
  const [address, setAddress] = useState("");
  const [label, setLabel] = useState("");
  const canRequest = available && Boolean(address.trim()) && !busy;

  const run = (commit: boolean) => {
    if (!canRequest) return;
    onBusy(true);
    onError("");
    const operation = commit ? subscribeCalendar : previewCalendarSubscription;
    void operation({ address: address.trim(), label: label.trim() }).then(
      (next) => {
        onBusy(false);
        onReport(next);
        if (commit) {
          setAddress("");
          onChanged();
        }
      },
      (reason: unknown) => {
        onBusy(false);
        onError(reason instanceof Error ? reason.message : "The calendar could not be read.");
      },
    );
  };

  return (
    <div className="calendar-import-form" role="tabpanel">
      <label>
        <span>Calendar address</span>
        <input
          type="url"
          value={address}
          placeholder="https://calendar.google.com/calendar/ical/…/basic.ics"
          autoComplete="off"
          spellCheck={false}
          disabled={!available || busy}
          onChange={(event) => {
            setAddress(event.currentTarget.value);
            onReport(null);
          }}
        />
      </label>
      <label>
        <span>Name</span>
        <input
          value={label}
          placeholder="Work calendar"
          disabled={!available || busy}
          onChange={(event) => setLabel(event.currentTarget.value)}
        />
      </label>
      <small>
        In Google Calendar, a calendar&apos;s settings give its secret address in iCal format. In
        Outlook, publish the calendar and copy its ICS link. Anyone holding the address can read the
        calendar, so ZeitBoard keeps it on this computer, shows only its host, and reads it again
        every hour.
      </small>
      <div className="calendar-import-actions">
        <button
          className="button secondary compact"
          type="button"
          disabled={!canRequest}
          onClick={() => run(false)}
        >
          {busy ? "Reading…" : "Preview"}
        </button>
        <button
          className="button primary compact"
          type="button"
          disabled={!canRequest || !report || report.imported || report.kind !== "ics"}
          onClick={() => run(true)}
        >
          Subscribe
        </button>
      </div>
    </div>
  );
}

type ImportMode = "file" | "caldav" | "address" | "account";

export interface CalDAVRefill {
  endpoint: string;
  label: string;
}

// No zone is sent with a calendar added here: the desktop places its floating
// times in its own zone, the one every refresh uses, so they never move when
// the calendar is read again.
export function CalendarImportPanel({
  available,
  onChanged,
  refill,
}: {
  available: boolean;
  onChanged: () => void;
  /** A calendar to import again: its address and name, ready for a sign-in. */
  refill?: CalDAVRefill;
}) {
  const [mode, setMode] = useState<ImportMode>(refill ? "caldav" : "file");
  const [file, setFile] = useState<CalendarFileSelection | null>(null);
  const [caldav, setCalDAV] = useState<CalDAVFields>({
    endpoint: refill?.endpoint ?? "",
    label: refill?.label ?? "",
    username: "",
    password: "",
  });
  const panelRef = useRef<HTMLElement>(null);
  useEffect(() => {
    if (!refill) return;
    const panel = panelRef.current;
    panel?.scrollIntoView?.({ block: "nearest" });
    panel?.querySelector<HTMLInputElement>('input[autocomplete="username"]')?.focus();
  }, [refill]);
  const [report, setReport] = useState<CalendarImportReport | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const fileReadVersion = useRef(0);

  const selectMode = (next: ImportMode) => {
    setMode(next);
    setReport(null);
    setError("");
    setCalDAV((current) => ({ ...current, password: "" }));
  };

  const chooseFile = (event: ChangeEvent<HTMLInputElement>) => {
    const version = ++fileReadVersion.current;
    const selected = event.currentTarget.files?.[0];
    setReport(null);
    setError("");
    if (!selected) {
      setFile(null);
      return;
    }
    if (!selected.name.toLowerCase().endsWith(".ics")) {
      setFile(null);
      setError("Choose a calendar file, ending in .ics.");
      return;
    }
    if (selected.size > maxCalendarFileBytes) {
      setFile(null);
      setError("That file is larger than 8 MB, more than ZeitBoard imports at once.");
      return;
    }
    void selected.text().then(
      (contents) => {
        if (fileReadVersion.current === version) {
          setFile({ fileName: selected.name, contents });
        }
      },
      () => {
        if (fileReadVersion.current === version) {
          setError("That file could not be read.");
        }
      },
    );
  };

  const changeCalDAV = (field: keyof CalDAVFields, value: string) => {
    setCalDAV((current) => ({ ...current, [field]: value }));
    if (field === "endpoint" || field === "username") setReport(null);
  };

  const runFile = (commit: boolean) => {
    if (!file || busy) return;
    setBusy(true);
    setError("");
    const operation = commit ? importCalendarFile : previewCalendarFile;
    void operation(file).then(
      (next) => {
        setBusy(false);
        setReport(next);
        if (commit) {
          setFile(null);
          onChanged();
        }
      },
      (reason: unknown) => {
        setBusy(false);
        setError(
          reason instanceof Error ? reason.message : "The calendar could not be added. Try again.",
        );
      },
    );
  };

  const runCalDAV = (commit: boolean) => {
    if (!caldav.endpoint.trim() || busy) return;
    setBusy(true);
    setError("");
    const operation = commit ? importCalDAVCalendar : previewCalDAVCalendar;
    void operation({
      endpoint: caldav.endpoint.trim(),
      label: caldav.label.trim(),
      username: caldav.username.trim(),
      password: caldav.password,
    }).then(
      (next) => {
        setBusy(false);
        setCalDAV((current) => ({ ...current, password: "" }));
        setReport(next);
        if (commit) onChanged();
      },
      (reason: unknown) => {
        setBusy(false);
        setCalDAV((current) => ({ ...current, password: "" }));
        setError(
          reason instanceof Error ? reason.message : "The calendar could not be added. Try again.",
        );
      },
    );
  };

  return (
    <section
      className="calendar-import-panel"
      aria-labelledby="calendar-import-title"
      ref={panelRef}
    >
      <h3 id="calendar-import-title">{refill ? `Refresh ${refill.label}` : "Add a calendar"}</h3>
      <div className="calendar-import-tabs" role="tablist" aria-label="Where the calendar is">
        <button
          type="button"
          role="tab"
          aria-selected={mode === "file"}
          onClick={() => selectMode("file")}
        >
          Calendar file
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={mode === "caldav"}
          onClick={() => selectMode("caldav")}
        >
          CalDAV account
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={mode === "address"}
          onClick={() => selectMode("address")}
        >
          Private address
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={mode === "account"}
          onClick={() => selectMode("account")}
        >
          Google or Microsoft
        </button>
      </div>

      {!available && (
        <p className="inline-notice">Calendars are added in the ZeitBoard app, not in a preview.</p>
      )}

      {mode === "file" && (
        <CalendarFileForm
          available={available}
          busy={busy}
          file={file}
          report={report}
          onChoose={chooseFile}
          onRun={runFile}
        />
      )}
      {mode === "caldav" && (
        <CalDAVForm
          available={available}
          busy={busy}
          fields={caldav}
          report={report}
          onChange={changeCalDAV}
          onRun={runCalDAV}
        />
      )}
      {mode === "address" && (
        <SubscriptionForm
          available={available}
          busy={busy}
          report={report}
          onBusy={setBusy}
          onReport={setReport}
          onError={setError}
          onChanged={onChanged}
        />
      )}
      {mode === "account" && (
        <CalendarAccountForm
          available={available}
          busy={busy}
          onBusy={setBusy}
          onReport={setReport}
          onError={setError}
          onChanged={onChanged}
        />
      )}

      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {report && <ImportReport report={report} />}
    </section>
  );
}
