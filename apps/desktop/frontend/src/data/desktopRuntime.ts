/**
 * The app behind the window. Wails 3 serves its script at one address, from the
 * same program as this page, so the two can never be of different versions. A
 * browser preview has no such address, and the window then shows sample data.
 *
 * The rest of the window knows two things only: methods it finds through
 * `findWailsMethod`, and announcements it hears through `runtime.EventsOn`.
 */

interface ToolkitScript {
  Call: { ByName(name: string, ...args: unknown[]): PromiseLike<unknown> };
  Events: { On(name: string, heard: (event: { data?: unknown }) => void): () => void };
}

export interface DesktopTarget {
  go?: unknown;
  runtime?: unknown;
}

const scriptAddress = "/wails/runtime.js";
const appService = "main.App";

const loadScript = () => import(/* @vite-ignore */ scriptAddress) as Promise<ToolkitScript>;

/** A Go error arrives wrapped in one of the script's own; what matters is its message. */
function bareMessage(reason: unknown): unknown {
  return reason instanceof Error && reason.name === "RuntimeError" ? reason.message : reason;
}

/** Whether there is an app behind the window. Call it before anything is shown. */
export async function connectDesktop(
  target: DesktopTarget = globalThis as DesktopTarget,
  load: () => Promise<ToolkitScript> = loadScript,
  service: string = appService,
): Promise<boolean> {
  let script: ToolkitScript;
  try {
    script = await load();
  } catch {
    return false;
  }
  const methods = new Proxy<Record<string, unknown>>(
    {},
    {
      get: (_, name) =>
        typeof name === "string"
          ? async (...args: unknown[]) => {
              try {
                return await script.Call.ByName(`${service}.${name}`, ...args);
              } catch (reason) {
                throw bareMessage(reason);
              }
            }
          : undefined,
    },
  );
  target.go = { main: { App: methods } };
  target.runtime = {
    EventsOn: (name: string, heard: (data: unknown) => void) =>
      script.Events.On(name, (event) => heard(event.data)),
  };
  return true;
}
