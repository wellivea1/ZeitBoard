import { useCallback, useEffect, useRef, useState } from "react";
import {
  allowDevices,
  closePairing,
  loadPairing,
  notifyDevicesChanged,
  openPairing,
  type Device,
  type Pairing,
} from "../data/devices";

/** How often the page asks whether the device has come. */
const lookEveryMs = 1500;
/** How long before its end a code is replaced, so that nobody races a clock. */
const renewBeforeMs = 90_000;

export interface PairingState {
  /** The code to show; undefined while it is made. */
  shown: Pairing | undefined;
  /** The device that came. */
  connected: Device | undefined;
  /** Windows has to be asked before a device can come. */
  blocked: boolean;
  error: string;
  busy: boolean;
  /** Has Windows ask, and then shows a code. */
  ask: () => void;
  /** Shows a new code, for another device or after something went wrong. */
  restart: () => void;
}

const words = (reason: unknown, otherwise: string) =>
  reason instanceof Error ? reason.message : otherwise;

/**
 * Shows a code for one new device until it comes. The code renews itself, and
 * the one before stays good until its own end, for a phone that just read it.
 */
export function usePairing(onConnected?: () => void): PairingState {
  const [shown, setShown] = useState<Pairing>();
  const [connected, setConnected] = useState<Device>();
  const [blocked, setBlocked] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [turn, setTurn] = useState(0);
  const open = useRef<string[]>([]);
  const heard = useRef(onConnected);
  useEffect(() => {
    heard.current = onConnected;
  });

  useEffect(() => {
    let over = false;
    let timer: number | undefined;
    let renewAt = 0;
    const codes = open;

    const make = async () => {
      const made = await openPairing();
      if (over) {
        if (made.id) void closePairing(made.id).catch(() => undefined);
        return;
      }
      if (made.blocked) {
        setBlocked(true);
        return;
      }
      // Two at the most: the one shown, and the one before it.
      codes.current = [...codes.current.slice(-1), made.id];
      renewAt = Date.parse(made.expiresAt) - renewBeforeMs;
      setBlocked(false);
      setShown(made);
      setError("");
      // The first code may have started the server that lists the devices.
      if (codes.current.length === 1) notifyDevicesChanged();
    };

    const look = async () => {
      try {
        if (codes.current.length === 0) {
          await make();
        } else if (document.visibilityState !== "hidden" || Date.now() > renewAt) {
          for (const id of codes.current) {
            const kept = await loadPairing(id);
            if (over) return;
            if (kept.state === "connected") {
              codes.current = codes.current.filter((other) => other !== id);
              setConnected(
                kept.device ?? { id: "", name: "Your device", kind: "phone", thisComputer: false },
              );
              notifyDevicesChanged();
              heard.current?.();
              return;
            }
          }
          if (Date.now() > renewAt) await make();
        }
      } catch (reason) {
        if (over) return;
        setError(words(reason, "The code could not be made. Try again."));
        return;
      }
      if (!over && codes.current.length > 0)
        timer = window.setTimeout(() => void look(), lookEveryMs);
    };
    void look();
    return () => {
      over = true;
      window.clearTimeout(timer);
      for (const id of codes.current) void closePairing(id).catch(() => undefined);
      codes.current = [];
    };
  }, [turn]);

  const restart = useCallback(() => {
    setShown(undefined);
    setConnected(undefined);
    setBlocked(false);
    setError("");
    setTurn((now) => now + 1);
  }, []);

  const ask = useCallback(() => {
    setBusy(true);
    setError("");
    void allowDevices().then(
      () => {
        setBusy(false);
        restart();
      },
      (reason: unknown) => {
        setBusy(false);
        setError(words(reason, "Windows did not answer. Try again."));
      },
    );
  }, [restart]);

  return { shown, connected, blocked, error, busy, ask, restart };
}
