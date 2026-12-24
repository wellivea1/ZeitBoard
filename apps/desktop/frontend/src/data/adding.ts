import { findWailsMethod, needsApp, unreadableAnswer, type WailsRoot } from "./wailsBridge";

// Linux only: ZeitBoard is one downloaded file there, which offers to add itself
// to the applications before it opens anything else (ADR-0094).

/** The service behind that page, and the address it opens at. */
export const addingService = "main.Adding";
export const addingAddress = "#/add";

export const offers = ["add", "update", "again", "older"] as const;

export interface AddingOffer {
  offer: (typeof offers)[number];
  /** The version of the file that was opened, and of the one that was added. */
  version: string;
  there: string;
}

async function call(name: string): Promise<unknown> {
  const method = findWailsMethod(globalThis as unknown as WailsRoot, [name]);
  if (!method) throw new Error(needsApp);
  return method();
}

export async function loadOffer(): Promise<AddingOffer> {
  const row = (await call("GetOffer")) as Partial<AddingOffer> | null;
  const offer = offers.find((known) => known === row?.offer);
  if (!offer || typeof row?.version !== "string" || typeof row.there !== "string") {
    throw new Error(unreadableAnswer);
  }
  return { offer, version: row.version, there: row.there };
}

/** Puts the file among the applications. ZeitBoard then opens from there. */
export const acceptOffer = () => call("Accept");

/** Opens the file where it lies, or the one that was added before. */
export const openAsItIs = () => call("OpenAsItIs");
