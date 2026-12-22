export type WailsMethod = (input?: unknown) => Promise<unknown>;

export interface WailsRoot {
  go?: unknown;
}

// A missing method in a desktop build is a service failure, not preview mode.
export function hasDesktopBridge(root: WailsRoot = globalThis as WailsRoot): boolean {
  return root.go !== undefined;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/** Said where a window has no app behind it, as in a browser preview. */
export const needsApp = "This works in the ZeitBoard app, not in a preview.";

/** Said when the app's answer is not one this window can read. */
export const unreadableAnswer = "Something went wrong inside ZeitBoard. Restart it and try again.";

// A host as an error names it: lowercase labels joined by dots.
const hostName = /^[a-z0-9-]+(\.[a-z0-9-]+)+$/;

/**
 * The sentence written for the owner in a Go error, or nothing.
 *
 * A Go error for the log is a lowercase clause without a full stop, by Go
 * convention, and one for the owner is a sentence. Code on the way may have put
 * its own clause before it ("save task: That task changed meanwhile."), and one
 * may begin with a host's name ("calendar.example.test could not be reached.").
 * Every message used to be shown, so "task revision conflict" reached the screen.
 */
export function ownerSentence(message: string): string | undefined {
  let rest = message.trim();
  for (;;) {
    const forOwner = /^[\p{Lu}\d“"]/u.test(rest) || hostName.test(rest.split(/\s/, 1)[0] ?? "");
    if (forOwner) return /[.!?…]$/.test(rest) ? rest : undefined;
    const clause = rest.indexOf(": ");
    if (clause < 0) return undefined;
    rest = rest.slice(clause + 2).trim();
  }
}

/** A failure with nothing written for the owner. Whoever shows it says what did not work. */
class UnexplainedFailure {
  readonly detail: string;

  constructor(detail: string) {
    this.detail = detail;
  }
}

function failure(reason: unknown): unknown {
  if (typeof reason !== "string") return reason;
  const sentence = ownerSentence(reason);
  if (sentence) return new Error(sentence);
  console.error(reason);
  return new UnexplainedFailure(reason);
}

export function findWailsMethod(
  root: WailsRoot,
  names: readonly string[],
): WailsMethod | undefined {
  const packages = root.go;
  if (!isRecord(packages)) return undefined;

  for (const packageValue of Object.values(packages)) {
    if (!isRecord(packageValue)) continue;
    for (const serviceValue of Object.values(packageValue)) {
      if (!isRecord(serviceValue)) continue;
      for (const name of names) {
        const candidate = serviceValue[name];
        if (typeof candidate === "function") {
          const method = candidate as (...args: unknown[]) => Promise<unknown>;
          // Wails forwards every argument it is handed and serialises an
          // undefined one as null. A Go method that takes no argument then
          // refuses the call, and the promise it returned never settles.
          return async (input?: unknown) => {
            try {
              return await (input === undefined
                ? method.call(serviceValue)
                : method.call(serviceValue, input));
            } catch (reason) {
              // Wails rejects with a Go error's bare message. Everything above
              // the bridge shows an Error's message, and its own words for
              // anything else.
              throw failure(reason);
            }
          };
        }
      }
    }
  }

  return undefined;
}
