import { useEffect, useRef, useState } from "react";
import {
  loadStartupSettings,
  saveStartupSettings,
  hideDesktopWindow,
  quitDesktop,
  type StartupSettings as StartupStatus,
} from "../../data/startup";
import { createCoalescedRefresh, type CoalescedRefresh } from "../../utils/coalescedRefresh";

function registrationLabel(status: StartupStatus | null) {
  if (!status?.available) return "Not offered here";
  if (!status.registered) return "Off";
  return status.matchesCurrent ? "On" : "Starts another copy of ZeitBoard";
}

export function StartupSettings() {
  const [status, setStatus] = useState<StartupStatus | null>(null);
  const [enabled, setEnabled] = useState(false);
  const [hidden, setHidden] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const busyRef = useRef(false);
  const dirty = useRef(false);
  const refreshRef = useRef<CoalescedRefresh | null>(null);

  const accept = (value: StartupStatus) => {
    setStatus(value);
    if (!dirty.current) {
      setEnabled(value.registered);
      setHidden(value.registered && value.matchesCurrent ? value.startHidden : true);
    }
  };

  useEffect(() => {
    const refresh = createCoalescedRefresh(
      loadStartupSettings,
      (value) => {
        accept(value);
        setError("");
      },
      (reason) => {
        setStatus(null);
        setError(
          reason instanceof Error
            ? reason.message
            : "This could not be read just now. It is tried again by itself.",
        );
      },
    );
    refreshRef.current = refresh;
    const request = () => {
      if (!busyRef.current && document.visibilityState !== "hidden") refresh.request();
    };
    refresh.request();
    const timer = window.setInterval(request, 15_000);
    window.addEventListener("focus", request);
    document.addEventListener("visibilitychange", request);
    return () => {
      refresh.dispose();
      window.clearInterval(timer);
      window.removeEventListener("focus", request);
      document.removeEventListener("visibilitychange", request);
    };
  }, []);

  const run = async (action: () => Promise<void>) => {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(true);
    setError("");
    setMessage("");
    refreshRef.current?.supersede();
    try {
      await action();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "That did not work. Try again.");
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  };

  const save = async () => {
    const value = await saveStartupSettings(enabled, hidden);
    dirty.current = false;
    accept(value);
    setMessage(
      value.registered
        ? "Saved. ZeitBoard starts when you sign in."
        : "Saved. ZeitBoard no longer starts by itself.",
    );
  };

  return (
    <section className="settings-section" aria-labelledby="startup-title">
      <div className="data-control-intro">
        <h2 id="startup-title">Starting and running</h2>
      </div>
      <div className="data-control-grid">
        <section className="data-control-card" aria-label="When you sign in">
          <h3>When you sign in</h3>
          <p>{registrationLabel(status)}</p>
          {status && !status.available ? (
            // Away from Windows, or for a data profile of its own, ZeitBoard
            // cannot register itself, and the desktop says what can instead.
            <p>{status.message}</p>
          ) : (
            <>
              <label className="startup-toggle">
                <input
                  type="checkbox"
                  checked={enabled}
                  disabled={busy || !status?.available}
                  onChange={(event) => {
                    dirty.current = true;
                    setEnabled(event.target.checked);
                  }}
                />
                <span>Start ZeitBoard when I sign in</span>
              </label>
              <label className="startup-toggle">
                <input
                  type="checkbox"
                  checked={hidden}
                  disabled={busy || !status?.available || !enabled}
                  onChange={(event) => {
                    dirty.current = true;
                    setHidden(event.target.checked);
                  }}
                />
                <span>Start with the window hidden</span>
              </label>
              <button
                type="button"
                className="button primary"
                disabled={busy || !status?.available}
                onClick={() => void run(save)}
              >
                Save
              </button>
            </>
          )}
        </section>
        <section className="data-control-card" aria-label="While ZeitBoard is running">
          <h3>While ZeitBoard is running</h3>
          {/* Nothing is said of the tray until it is known whether there is one. */}
          {status?.trayAvailable ? (
            <p>Closing the window leaves it running beside the clock.</p>
          ) : status ? (
            <p>
              ZeitBoard could not put its icon beside the clock, so closing the window quits it.
            </p>
          ) : null}
          <button
            type="button"
            className="button secondary"
            disabled={busy || !status?.trayAvailable}
            onClick={() => void run(hideDesktopWindow)}
          >
            Hide the window
          </button>
          <button
            type="button"
            className="button secondary"
            disabled={busy || !status}
            onClick={() => void run(quitDesktop)}
          >
            Quit ZeitBoard
          </button>
        </section>
      </div>
      {status?.available && status.message && <p className="settings-copy">{status.message}</p>}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {message && <p role="status">{message}</p>}
      <button
        type="button"
        className="button secondary"
        disabled={busy}
        onClick={() => refreshRef.current?.request()}
      >
        Check again
      </button>
    </section>
  );
}
