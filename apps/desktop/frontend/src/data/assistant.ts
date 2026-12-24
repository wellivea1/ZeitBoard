import { normalizeFigures, type AssistantFigure } from "./assistantFigures";
import { normalizeProposal, type BackendProposal } from "./backendProposals";
import { findWailsMethod, type WailsRoot } from "./wailsBridge";

// Assistant chat surface (spec §4, ADR-0010): every reply is propose-only —
// proposals land in the same approval queue, and the desktop sends only a
// redacted planning context (task ids and bounds; titles never leave the
// device — the Go binding re-attaches them locally for display).

export interface AssistantStatus {
  enabled: boolean;
  configured: boolean;
  provider?: string;
  model?: string;
  /** How hard the owner asked the model to think; absent when ZeitBoard picks. */
  reasoning?: string;
  /** "chatgpt_plan" when the owner's ChatGPT plan pays for the answers. */
  auth?: string;
  /** What a ChatGPT sign-in still needs, while it is not configured. */
  problem?: AssistantReason;
  message?: string;
}

/**
 * Why the provider gave no answer, in terms the owner can act on (ADR-0066).
 * The server says the same in its answer; the rail adds what to do.
 */
export type AssistantReason =
  | "usage_limit"
  | "busy"
  | "sign_in_needed"
  | "sign_in_ended"
  | "plan_not_shared"
  | "not_eligible"
  | "not_enabled"
  | "model_needed"
  | "model_unavailable"
  | "refused";

const reasons: readonly AssistantReason[] = [
  "usage_limit",
  "busy",
  "sign_in_needed",
  "sign_in_ended",
  "plan_not_shared",
  "not_eligible",
  "not_enabled",
  "model_needed",
  "model_unavailable",
  "refused",
];

function reason(value: unknown): AssistantReason | undefined {
  return reasons.find((known) => known === value);
}

/** Whether the owner's ChatGPT plan pays for the assistant. */
export function usesChatGPTPlan(status: Pick<AssistantStatus, "auth"> | undefined): boolean {
  return status?.auth === "chatgpt_plan";
}

export type AssistantResult =
  | "answer_only"
  | "proposal_pending"
  | "refused_medical"
  | "stopped"
  | "unknown"
  | "unavailable";

/** One earlier exchange, sent along so that an answer to the assistant's own question makes sense. */
export interface AssistantExchange {
  asked: string;
  /** The answer as the model may be reminded of it: a reply's `said`. */
  answered: string;
  /** The time it suggested with the answer, if it did. */
  proposalId?: string;
  /** What it showed with the answer: a reply's `shown`. */
  shown?: string;
}

export interface AssistantReply {
  available: boolean;
  /** Answered from this computer's own records: no server or model was asked. */
  local?: boolean;
  result: AssistantResult;
  /** The answer, with an id in brackets where a name belongs. */
  answer: string;
  /** What each of those ids is called on this computer. */
  names?: Record<string, string>;
  figures?: AssistantFigure[];
  /** The answer and its figures as they go back with the next message. */
  said?: string;
  shown?: string;
  configured: boolean;
  provider?: string;
  model?: string;
  reasoning?: string;
  auth?: string;
  reason?: AssistantReason;
  proposals: BackendProposal[];
}

type UnknownRecord = Record<string, unknown>;

export const assistantUnavailableMessage =
  "The assistant works in the ZeitBoard app, once your own server is connected.";

const browserStatus: AssistantStatus = {
  enabled: false,
  configured: false,
  message: assistantUnavailableMessage,
};

function isRecord(value: unknown): value is UnknownRecord {
  return typeof value === "object" && value !== null;
}

function str(value: unknown): string | undefined {
  return typeof value === "string" && value.length > 0 ? value : undefined;
}

function result(value: unknown): AssistantResult {
  if (
    value === "answer_only" ||
    value === "proposal_pending" ||
    value === "refused_medical" ||
    value === "stopped" ||
    value === "unavailable"
  ) {
    return value;
  }
  return "unknown";
}

export function normalizeAssistantStatus(value: unknown): AssistantStatus | undefined {
  if (!isRecord(value) || typeof value.enabled !== "boolean") return undefined;
  const provider = str(value.provider);
  const model = str(value.model);
  const reasoning = str(value.reasoning);
  const auth = str(value.auth);
  const problem = reason(value.problem);
  const message = str(value.message);
  return {
    enabled: value.enabled,
    configured: value.configured === true,
    ...(provider ? { provider } : {}),
    ...(model ? { model } : {}),
    ...(reasoning ? { reasoning } : {}),
    ...(auth ? { auth } : {}),
    ...(problem ? { problem } : {}),
    ...(message ? { message } : {}),
  };
}

export function normalizeAssistantReply(value: unknown): AssistantReply | undefined {
  if (!isRecord(value) || typeof value.available !== "boolean") return undefined;
  const answer = str(value.answer) ?? "";
  const provider = str(value.provider);
  const model = str(value.model);
  const auth = str(value.auth);
  const why = reason(value.reason);
  const reasoning = str(value.reasoning);
  const said = str(value.said);
  const shown = str(value.shown);
  const names = Object.fromEntries(
    Object.entries(isRecord(value.names) ? value.names : {}).filter(
      (entry): entry is [string, string] => typeof entry[1] === "string",
    ),
  );
  const figures = normalizeFigures(value.figures);
  const proposals: BackendProposal[] = [];
  if (Array.isArray(value.proposals)) {
    for (const item of value.proposals) {
      const proposal = normalizeProposal(item);
      if (!proposal) return undefined;
      proposals.push(proposal);
    }
  }
  return {
    available: value.available,
    result: result(value.result),
    answer,
    ...(Object.keys(names).length > 0 ? { names } : {}),
    ...(figures.length > 0 ? { figures } : {}),
    ...(said ? { said } : {}),
    ...(shown ? { shown } : {}),
    ...(value.local === true ? { local: true } : {}),
    configured: value.configured === true,
    ...(provider ? { provider } : {}),
    ...(model ? { model } : {}),
    ...(reasoning ? { reasoning } : {}),
    ...(auth ? { auth } : {}),
    ...(why ? { reason: why } : {}),
    proposals,
  };
}

export async function loadAssistantStatus(
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<AssistantStatus> {
  const method = findWailsMethod(root, ["GetAssistantStatus"]);
  if (!method) return browserStatus;
  try {
    const normalized = normalizeAssistantStatus(await method());
    if (normalized) return normalized;
  } catch {
    // fall through
  }
  return browserStatus;
}

// Whether figures are drawn under answers, kept in this window as its other
// looks are. They are, unless the owner wants words only.
const figuresKey = "zeitboard.assistant.figures";

export function figuresWanted(): boolean {
  try {
    return window.localStorage.getItem(figuresKey) !== "off";
  } catch {
    return true;
  }
}

export function wantFigures(wanted: boolean) {
  try {
    window.localStorage.setItem(figuresKey, wanted ? "on" : "off");
  } catch {
    // Without storage the choice lasts as long as the window's default.
  }
}

export async function sendAssistantMessage(
  message: string,
  earlier: AssistantExchange[] = [],
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<AssistantReply> {
  const method = findWailsMethod(root, ["SendAssistantMessage"]);
  if (!method) {
    return {
      available: false,
      result: "unavailable",
      answer: assistantUnavailableMessage,
      configured: false,
      proposals: [],
    };
  }
  const normalized = normalizeAssistantReply(
    await method({ message, earlier, wordsOnly: !figuresWanted() }),
  );
  if (!normalized) throw new Error("The assistant's answer could not be read. Ask again.");
  return normalized;
}

/** Stops the message now being answered; its reply then says that it stopped. */
export async function stopAssistantMessage(root: WailsRoot = globalThis as unknown as WailsRoot) {
  await findWailsMethod(root, ["StopAssistantMessage"])?.();
}

// The assistant on the owner's ChatGPT plan (ADR-0066). The server holds the
// sign-in; the desktop opens it in the browser and relays the browser's
// answer, and this window only ever sees where it stands.

export type AssistantConnectionState = "disconnected" | "connected" | "sign_in_ended";

export interface AssistantConnection {
  /** False when there is no server to ask; message says why. */
  reachable: boolean;
  /** False when the server's configuration names a provider of its own. */
  offered: boolean;
  state?: AssistantConnectionState;
  email?: string;
  model?: string;
  /** How hard the owner asked the model to think; absent when ZeitBoard picks. */
  reasoning?: string;
  problem?: string;
  message?: string;
  /** Answers a disconnection: false when ChatGPT did not confirm it. */
  revoked?: boolean;
}

export interface AssistantModel {
  slug: string;
  displayName: string;
  /** The levels it can be asked to think at, least first. */
  reasoning: string[];
}

/**
 * Sent when the sign-in or its model changes, or an answer says that it has, so
 * that an open rail and an open settings card both read again.
 */
export const assistantConnectionChangedEvent = "zeitboard:assistant-connection-changed";

function connectionState(value: unknown): AssistantConnectionState | undefined {
  return value === "disconnected" || value === "connected" || value === "sign_in_ended"
    ? value
    : undefined;
}

export function normalizeAssistantConnection(value: unknown): AssistantConnection | undefined {
  if (!isRecord(value) || typeof value.reachable !== "boolean") return undefined;
  const state = connectionState(value.state);
  const email = str(value.email);
  const model = str(value.model);
  const reasoning = str(value.reasoning);
  const problem = str(value.problem);
  const message = str(value.message);
  return {
    reachable: value.reachable,
    offered: value.offered === true,
    ...(state ? { state } : {}),
    ...(email ? { email } : {}),
    ...(model ? { model } : {}),
    ...(reasoning ? { reasoning } : {}),
    ...(problem ? { problem } : {}),
    ...(message ? { message } : {}),
    ...(typeof value.revoked === "boolean" ? { revoked: value.revoked } : {}),
  };
}

async function callAssistant(name: string, root: WailsRoot, input?: unknown): Promise<unknown> {
  const method = findWailsMethod(root, [name]);
  if (!method) throw new Error(assistantUnavailableMessage);
  return method(input);
}

async function connectionFrom(name: string, root: WailsRoot, input?: unknown) {
  const connection = normalizeAssistantConnection(await callAssistant(name, root, input));
  if (!connection)
    throw new Error("ZeitBoard could not tell whether the assistant is signed in. Try again.");
  window.dispatchEvent(new Event(assistantConnectionChangedEvent));
  return connection;
}

/** Where the sign-in stands; null in a window without the desktop app. */
export async function loadAssistantConnection(
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<AssistantConnection | null> {
  const method = findWailsMethod(root, ["GetAssistantConnection"]);
  if (!method) return null;
  const connection = normalizeAssistantConnection(await method());
  if (!connection)
    throw new Error("ZeitBoard could not tell whether the assistant is signed in. Try again.");
  return connection;
}

/**
 * Opens ChatGPT's sign-in in the browser and waits, for up to ten minutes,
 * for it to come back.
 */
export function connectChatGPT(root: WailsRoot = globalThis as unknown as WailsRoot) {
  return connectionFrom("ConnectChatGPT", root);
}

export async function cancelChatGPTSignIn(root: WailsRoot = globalThis as unknown as WailsRoot) {
  await callAssistant("CancelChatGPTSignIn", root);
}

export function disconnectChatGPT(root: WailsRoot = globalThis as unknown as WailsRoot) {
  return connectionFrom("DisconnectChatGPT", root);
}

/** Sets the model the assistant asks, and how hard it thinks: "" lets ZeitBoard pick. */
export function chooseAssistantModel(
  model: string,
  reasoning: string,
  root: WailsRoot = globalThis as unknown as WailsRoot,
) {
  return connectionFrom("ChooseAssistantModel", root, { model, reasoning });
}

export async function listAssistantModels(
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<AssistantModel[]> {
  const value = await callAssistant("ListAssistantModels", root);
  if (!Array.isArray(value)) throw new Error("Your plan's models could not be read. Try again.");
  return value.flatMap((item: unknown) => {
    if (!isRecord(item)) return [];
    const slug = str(item.slug);
    const displayName = str(item.displayName);
    const reasoning = Array.isArray(item.reasoning)
      ? item.reasoning.filter((level): level is string => typeof level === "string")
      : [];
    return slug && displayName ? [{ slug, displayName, reasoning }] : [];
  });
}

/** Opens ChatGPT's usage settings, or OpenAI's help, in the browser. */
export async function openAssistantPage(
  page: "usage" | "help",
  root: WailsRoot = globalThis as unknown as WailsRoot,
) {
  await callAssistant("OpenAssistantPage", root, { page });
}

/** Opens the page of the sign-in that is waiting once more. */
export async function reopenChatGPTSignIn(root: WailsRoot = globalThis as unknown as WailsRoot) {
  await callAssistant("ReopenChatGPTSignIn", root);
}

// OpenAI asks that a first connection say, once, that the plan now pays.
const planWelcomedKey = "zeitboard.assistant.chatgptWelcomed";

export function planWelcomed(): boolean {
  try {
    return window.localStorage.getItem(planWelcomedKey) === "true";
  } catch {
    return false;
  }
}

export function rememberPlanWelcomed() {
  try {
    window.localStorage.setItem(planWelcomedKey, "true");
  } catch {
    // Said again next time, which is better than never.
  }
}
