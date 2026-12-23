import { useEffect, useEffectEvent, useRef, useState } from "react";
import { createCoalescedRefresh, type CoalescedRefresh } from "../utils/coalescedRefresh";

/**
 * The state of something outside this window, which can change without it: read
 * now, every fifteen seconds and on coming back, and changed one action at a
 * time. While it cannot be read there is no value, only why.
 */
export function useSystemStatus<T>(load: () => Promise<T>) {
  const [status, setStatus] = useState<T | null>(null);
  const [busy, setBusy] = useState(false);
  // Two kinds of trouble. That it can be read again ends the first, and says
  // nothing of the second, which may not have been seen yet.
  const [unread, setUnread] = useState("");
  const [failed, setFailed] = useState("");
  const [message, setMessage] = useState("");
  const working = useRef(false);
  const refresher = useRef<CoalescedRefresh | null>(null);
  const read = useEffectEvent(load);

  useEffect(() => {
    const refresh = createCoalescedRefresh(
      () => read(),
      (value: T) => {
        setStatus(value);
        setUnread("");
      },
      (reason) => {
        setStatus(null);
        setUnread(
          reason instanceof Error
            ? reason.message
            : "This could not be read just now. It is tried again by itself.",
        );
      },
    );
    refresher.current = refresh;
    const request = () => {
      if (!working.current && document.visibilityState !== "hidden") refresh.request();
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

  /** Runs one change. It answers with the new state, or with words to say. */
  const run = async (action: () => Promise<T | string | void>) => {
    if (working.current) return;
    working.current = true;
    setBusy(true);
    setFailed("");
    setMessage("");
    refresher.current?.supersede();
    try {
      const result = await action();
      if (typeof result === "string") setMessage(result);
      else if (result) setStatus(result as T);
    } catch (reason) {
      setFailed(reason instanceof Error ? reason.message : "That did not work. Try again.");
    } finally {
      working.current = false;
      setBusy(false);
    }
  };

  return { status, busy, error: failed || unread, message, run };
}
