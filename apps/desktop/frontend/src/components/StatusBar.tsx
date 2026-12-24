import { useId, useRef, useState } from "react";
import {
  clearReportedStatus,
  deliveryWords,
  loadReportedStatus,
  reportableStatuses,
  reportStatus,
  shareReportedStatus,
  statusChangedEvent,
  statusLifetimes,
  statusUnavailable,
  type ReportableStatus,
  type ReportedStatus,
} from "../data/status";
import { sleepDataChangedEvent } from "../data/sleepDataEvents";
import { useDismiss } from "../state/useDismiss";
import { useLoaded } from "../state/useLoaded";
import { Icon } from "./Icon";

// What the owner says about now, on one line under the buttons that record sleep
// (ADR-0070). A report is the owner's word: it stands until the time shown or
// until it is cleared, and it moves no forecast. The line opens the three things
// that can be said, for how long, and whether share links may show it. What
// stands is changed there and then; with nothing standing, the length and the
// tick are for the next one, and start from the owner's usual choices.

export function StatusBar() {
  const { data: loaded, set } = useLoaded<ReportedStatus>(loadReportedStatus, {
    // The sleep buttons can report a status too, when the owner asked for it.
    events: [statusChangedEvent, sleepDataChangedEvent],
    // A status lapses by itself, so what stands is read again as time passes.
    expires: true,
    fallback: () => statusUnavailable,
  });
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [shareNext, setShareNext] = useState<boolean | undefined>(undefined);
  // Zero is the status's own usual length.
  const [nextMinutes, setNextMinutes] = useState(0);
  const box = useRef<HTMLElement>(null);
  const line = useRef<HTMLButtonElement>(null);
  const id = useId();
  useDismiss(open, box, line, () => setOpen(false));

  if (!loaded || loaded.status !== "ok") return null;
  const standing = loaded.reported;
  const shared = standing ? loaded.shared : (shareNext ?? loaded.settings.shareByDefault);

  const run = async (action: () => Promise<ReportedStatus>) => {
    setBusy(true);
    setError("");
    try {
      set(await action());
      setShareNext(undefined);
      setNextMinutes(0);
      return true;
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "That did not work.");
      return false;
    } finally {
      setBusy(false);
    }
  };
  // Once it is said, or taken back, there is nothing more to choose.
  const say = async (action: () => Promise<ReportedStatus>) => {
    if (!(await run(action))) return;
    setOpen(false);
    line.current?.focus();
  };
  const report = (status: ReportableStatus) =>
    say(() => reportStatus({ status, shared, minutes: standing ? 0 : nextMinutes }));
  const chooseLength = (minutes: number) => {
    if (standing) void run(() => reportStatus({ status: standing, shared, minutes }));
    else setNextMinutes(minutes);
  };
  const chooseSharing = (share: boolean) => {
    if (standing) void run(() => shareReportedStatus(share));
    else setShareNext(share);
  };

  const said = standing ? loaded.reportedLabel : "Not set";
  return (
    <section className="status-bar" aria-label="Your status" ref={box}>
      <span className="section-kicker" aria-hidden="true">
        Status
      </span>
      <button
        className="status-line"
        type="button"
        ref={line}
        data-set={standing ? true : undefined}
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-label={`Status: ${said}`}
        onClick={() => setOpen(!open)}
      >
        {said}
        <Icon name="chevron" />
      </button>
      {/* Until when, who may see it, and whether it has got there. */}
      <p className="status-standing" role="status">
        {standing &&
          [
            `Until ${loaded.untilLabel}.`,
            loaded.shared && "Your share links may show it.",
            deliveryWords(loaded),
          ]
            .filter(Boolean)
            .join(" ")}
      </p>
      {open && (
        <div className="status-panel" id={id} role="group" aria-label="Set your status">
          {reportableStatuses.map((item) => (
            <button
              type="button"
              key={item.status}
              disabled={busy}
              aria-pressed={standing === item.status}
              onClick={() => void report(item.status)}
            >
              <Icon name="check" />
              {item.label}
            </button>
          ))}
          <label>
            Lasts
            <select
              value={standing ? "" : nextMinutes}
              disabled={busy}
              onChange={(event) => chooseLength(Number(event.target.value))}
            >
              {standing && (
                <option value="" hidden>
                  until {loaded.untilLabel}
                </option>
              )}
              {statusLifetimes.map((item) => (
                <option key={item.minutes} value={item.minutes}>
                  {item.label}
                </option>
              ))}
            </select>
          </label>
          <label>
            <input
              type="checkbox"
              checked={shared}
              disabled={busy}
              onChange={(event) => chooseSharing(event.target.checked)}
            />
            Show it on my share links
          </label>
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          <p className="row-words">
            {standing && (
              <button type="button" disabled={busy} onClick={() => void say(clearReportedStatus)}>
                Clear
              </button>
            )}
            <a href="#/sharing" data-quiet>
              Who sees it
            </a>
          </p>
        </div>
      )}
    </section>
  );
}
