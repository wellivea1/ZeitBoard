import { findWailsMethod, needsApp, unreadableAnswer, type WailsRoot } from "./wailsBridge";

// Which ZeitBoard this is, and whether there is a newer one.

export interface Update {
  version: string;
  /** ZeitBoard asks GitHub once a day. */
  daily: boolean;
  /** The newest one, when it is newer than this; otherwise empty. */
  newest: string;
  /** GitHub was asked at least once. */
  asked: boolean;
  /** Its owner does not want Home to name this one again. */
  hidden: boolean;
  /** ZeitBoard removes itself here, as no list of apps does. */
  removable: boolean;
  /** It runs from a downloaded file that can still be added to the applications. */
  addable: boolean;
  /** The licences of what others made came with it. */
  licences: boolean;
}

/** A newer version was found, or what is known of it changed. */
export const updateChangedEvent = "zeitboard:update-changed";

function normalizeUpdate(value: unknown): Update | undefined {
  if (typeof value !== "object" || value === null) return undefined;
  const row = value as Record<string, unknown>;
  if (typeof row.version !== "string" || !row.version) return undefined;
  return {
    version: row.version,
    daily: row.daily === true,
    newest: typeof row.newest === "string" ? row.newest : "",
    asked: row.asked === true,
    hidden: row.hidden === true,
    removable: row.removable === true,
    addable: row.addable === true,
    licences: row.licences === true,
  };
}

const app = () => globalThis as unknown as WailsRoot;

async function ask(name: string, input?: unknown): Promise<Update> {
  const method = findWailsMethod(app(), [name]);
  if (!method) throw new Error(needsApp);
  const update = normalizeUpdate(await method(input));
  if (!update) throw new Error(unreadableAnswer);
  return update;
}

async function change(name: string, input?: unknown): Promise<Update> {
  const update = await ask(name, input);
  window.dispatchEvent(new Event(updateChangedEvent));
  return update;
}

/** Null outside the app, which has no version of its own. */
export const loadUpdate = async (): Promise<Update | null> =>
  findWailsMethod(app(), ["GetUpdate"]) ? ask("GetUpdate") : null;

export const setDailyUpdates = (daily: boolean) => change("SetDailyUpdates", { daily });
export const lookForUpdate = () => change("LookForUpdate");
export const hideUpdate = () => change("HideUpdate");

/** What others made that is in ZeitBoard, with its licences. */
export async function loadLicences(): Promise<string> {
  const method = findWailsMethod(app(), ["GetLicences"]);
  if (!method) throw new Error(needsApp);
  const text = await method();
  if (typeof text !== "string") throw new Error(unreadableAnswer);
  return text;
}

/** Puts its file among the applications. ZeitBoard closes, and opens from there. */
export async function addZeitBoard(): Promise<void> {
  const method = findWailsMethod(app(), ["AddZeitBoard"]);
  if (!method) throw new Error(needsApp);
  await method();
}

/** Ends ZeitBoard and takes it from this account, with its records or without. */
export async function removeZeitBoard(records: boolean): Promise<void> {
  const method = findWailsMethod(app(), ["RemoveZeitBoard"]);
  if (!method) throw new Error(needsApp);
  await method({ records });
}

/** Opens the page the newer version is downloaded from. */
export async function openUpdatePage(): Promise<void> {
  const method = findWailsMethod(app(), ["OpenUpdatePage"]);
  if (!method) throw new Error(needsApp);
  await method();
}
