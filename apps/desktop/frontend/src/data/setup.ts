import { normalizeQRCode, type QRCodeDrawing } from "./devices";
import { findWailsMethod, needsApp, unreadableAnswer, type WailsRoot } from "./wailsBridge";

// Setting ZeitBoard up: the parts of it, how each stands, and whether Home is
// still the page that does them. The app says which are done; the words belong
// to the window.

const stepIds = [
  "server",
  "phone",
  "nights",
  "calendar",
  "assistant",
  "computer",
  "reaching",
] as const;
export type SetupStepId = (typeof stepIds)[number];

export interface SetupStep {
  id: SetupStepId;
  done: boolean;
  skipped: boolean;
  /** There is nothing to do for it on this computer. */
  unavailable: boolean;
  /** How it stands, once it is done. */
  summary: string;
}

export interface Setup {
  /** Home is the setup. */
  open: boolean;
  /** Its server is on another computer. */
  appOnly: boolean;
  steps: SetupStep[];
}

export type SetupPage =
  | "phone-app"
  | "takeout"
  | "google-calendar"
  | "outlook-calendar"
  | "icloud-calendar";

export interface PhoneApp {
  address: string;
  qrCode: QRCodeDrawing;
}

type UnknownRecord = Record<string, unknown>;

const isRecord = (value: unknown): value is UnknownRecord =>
  typeof value === "object" && value !== null;
const text = (value: unknown) => (typeof value === "string" ? value : "");

export function normalizeSetup(value: unknown): Setup | undefined {
  if (!isRecord(value) || !Array.isArray(value.steps)) return undefined;
  const steps: SetupStep[] = [];
  for (const item of value.steps) {
    if (!isRecord(item)) return undefined;
    // A part this window has no words for is left out rather than shown blank.
    const id = stepIds.find((known) => known === item.id);
    if (!id || steps.some((step) => step.id === id)) continue;
    steps.push({
      id,
      done: item.done === true,
      skipped: item.skipped === true,
      unavailable: item.unavailable === true,
      summary: text(item.summary),
    });
  }
  return { open: value.open === true, appOnly: value.appOnly === true, steps };
}

const app = () => globalThis as unknown as WailsRoot;

async function ask(name: string, input?: unknown): Promise<Setup> {
  const method = findWailsMethod(app(), [name]);
  if (!method) throw new Error(needsApp);
  const setup = normalizeSetup(await method(input));
  if (!setup) throw new Error(unreadableAnswer);
  return setup;
}

/** Null outside the app, which has nothing to set up. */
export async function loadSetup(): Promise<Setup | null> {
  return findWailsMethod(app(), ["GetSetup"]) ? ask("GetSetup") : null;
}

/** Leaves a part for later. */
export const skipSetupStep = (step: SetupStepId) => ask("SkipSetupStep", { step });

/** Gives Home back to the nights ahead. */
export const finishSetup = () => ask("FinishSetup");

/** Opens one of the pages the setup needs, in the browser. */
export async function openSetupPage(page: SetupPage): Promise<void> {
  const method = findWailsMethod(app(), ["OpenSetupPage"]);
  if (!method) throw new Error(needsApp);
  await method({ page });
}

/** Where the phone gets the app, as an address and for its camera. */
export async function loadPhoneApp(): Promise<PhoneApp> {
  const method = findWailsMethod(app(), ["GetPhoneApp"]);
  if (!method) throw new Error(needsApp);
  const value = await method();
  const qrCode = isRecord(value) ? normalizeQRCode(value.qrCode) : undefined;
  if (!isRecord(value) || !qrCode) throw new Error(unreadableAnswer);
  return { address: text(value.address), qrCode };
}
