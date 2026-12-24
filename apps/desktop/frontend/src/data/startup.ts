import { findWailsMethod, needsApp, unreadableAnswer, type WailsRoot } from "./wailsBridge";

export interface StartupSettings {
  available: boolean;
  registered: boolean;
  matchesCurrent: boolean;
  startHidden: boolean;
  trayAvailable: boolean;
  /** Closing the window leaves ZeitBoard running. */
  goesOn: boolean;
  message: string;
}

/** Where ZeitBoard waits while its window is closed. A usual desktop on Linux shows no icon for it. */
export const waits = (status: StartupSettings) =>
  status.trayAvailable || !status.goesOn ? "beside the clock" : "in the background";

/** How the window comes back where no icon shows it. */
export const reopening = (status: StartupSettings) =>
  status.trayAvailable || !status.goesOn ? "" : ". Open it again to see it";

async function call(name: string, input?: unknown) {
  const method = findWailsMethod(globalThis as WailsRoot, [name]);
  if (!method) throw new Error(needsApp);
  return method(input);
}

function status(value: unknown): StartupSettings {
  if (typeof value !== "object" || value === null) throw new Error(needsApp);
  const row = value as Record<string, unknown>;
  if (
    ["available", "registered", "matchesCurrent", "startHidden", "trayAvailable", "goesOn"].some(
      (key) => typeof row[key] !== "boolean",
    ) ||
    typeof row.message !== "string"
  ) {
    throw new Error(unreadableAnswer);
  }
  return row as unknown as StartupSettings;
}

export async function loadStartupSettings() {
  return status(await call("GetStartupSettings"));
}
export async function saveStartupSettings(enabled: boolean, startHidden: boolean) {
  return status(await call("SetStartupSettings", { enabled, startHidden }));
}
export async function hideDesktopWindow() {
  await call("HideWindow");
}
export async function quitDesktop() {
  await call("QuitApp");
}
