import { notifyReviewQueueChanged } from "./reviewQueue";
import { findWailsMethod, needsApp, unreadableAnswer, type WailsRoot } from "./wailsBridge";

// The phone, other computers and what keeps them in step (ADR-0089, 0090).

export type DeviceKind = "computer" | "phone" | "connector";

export interface Device {
  id: string;
  name: string;
  kind: DeviceKind;
  thisComputer: boolean;
  /** When it last asked for something, ISO 8601. */
  lastSeenAt?: string;
}

export interface Devices {
  /** What keeps them in step: nothing yet, this computer, or a server elsewhere. */
  server: "none" | "here" | "elsewhere";
  serverName: string;
  /** Set up to have its server on another computer. */
  appOnly: boolean;
  /** This computer first. */
  devices: Device[];
  /** On a network where nothing was ever connected, so devices get no answer. */
  unanswered: boolean;
  /** Windows keeps devices away from this computer. */
  blocked: boolean;
  /** Why the list could not be read. */
  problem: string;
}

/** A QR Code as one shape in a square of `size` units. */
export interface QRCodeDrawing {
  size: number;
  path: string;
}

/** A code shown for one new device. */
export interface Pairing {
  id: string;
  code: string;
  qrCode: QRCodeDrawing;
  expiresAt: string;
  state: "waiting" | "connected" | "ended";
  device?: Device;
  /** No code: Windows would keep the device out, and has to be asked first. */
  blocked: boolean;
  /** A command that lets the device in, where a firewall may keep it out. */
  letIn: string;
}

/** The devices changed here, or one of them came. */
export const devicesChangedEvent = "zeitboard:devices-changed";

type UnknownRecord = Record<string, unknown>;

const isRecord = (value: unknown): value is UnknownRecord =>
  typeof value === "object" && value !== null;
const text = (value: unknown) => (typeof value === "string" ? value : "");
const instant = (value: unknown) =>
  typeof value === "string" && Number.isFinite(Date.parse(value)) ? value : undefined;

function normalizeDevice(value: unknown): Device | undefined {
  if (!isRecord(value) || !text(value.name)) return undefined;
  return {
    id: text(value.id),
    name: text(value.name),
    // A device from before kinds were kept is a computer more often than not.
    kind: value.kind === "phone" || value.kind === "connector" ? value.kind : "computer",
    thisComputer: value.thisComputer === true,
    ...(instant(value.lastSeenAt) ? { lastSeenAt: instant(value.lastSeenAt) } : {}),
  };
}

export function normalizeDevices(value: unknown): Devices | undefined {
  if (!isRecord(value) || !Array.isArray(value.devices)) return undefined;
  return {
    server: value.server === "here" || value.server === "elsewhere" ? value.server : "none",
    serverName: text(value.serverName),
    appOnly: value.appOnly === true,
    devices: value.devices.map(normalizeDevice).filter((device) => device !== undefined),
    unanswered: value.unanswered === true,
    blocked: value.blocked === true,
    problem: text(value.problem),
  };
}

export function normalizeQRCode(value: unknown): QRCodeDrawing | undefined {
  if (!isRecord(value) || typeof value.size !== "number" || value.size < 21) return undefined;
  const path = text(value.path);
  // Only the shape that the app draws: this goes into the page as it is.
  return /^(M\d+ \d+h\d+v1h-\d+z)+$/.test(path) ? { size: value.size, path } : undefined;
}

export function normalizePairing(value: unknown): Pairing | undefined {
  if (!isRecord(value)) return undefined;
  const state = value.state;
  if (state !== "waiting" && state !== "connected" && state !== "ended") return undefined;
  return {
    id: text(value.id),
    code: text(value.code),
    qrCode: normalizeQRCode(value.qrCode) ?? { size: 0, path: "" },
    expiresAt: instant(value.expiresAt) ?? "",
    state,
    blocked: value.blocked === true,
    letIn: text(value.letIn),
    ...(normalizeDevice(value.device) ? { device: normalizeDevice(value.device) } : {}),
  };
}

const inApp = () => globalThis as unknown as WailsRoot;

async function call<T>(
  name: string,
  normalize: (value: unknown) => T | undefined,
  input: unknown,
  root: WailsRoot,
): Promise<T> {
  const method = findWailsMethod(root, [name]);
  if (!method) throw new Error(needsApp);
  const result = normalize(await method(input));
  if (result === undefined) throw new Error(unreadableAnswer);
  return result;
}

/** A preview has only itself. */
const previewDevices: Devices = {
  server: "none",
  serverName: "",
  appOnly: false,
  devices: [{ id: "", name: "This computer", kind: "computer", thisComputer: true }],
  unanswered: false,
  blocked: false,
  problem: "",
};

export async function loadDevices(root: WailsRoot = inApp()): Promise<Devices> {
  if (!findWailsMethod(root, ["GetDevices"])) return previewDevices;
  return call("GetDevices", normalizeDevices, undefined, root);
}

async function change(name: string, input: unknown, root: WailsRoot): Promise<Devices> {
  const devices = await call(name, normalizeDevices, input, root);
  notifyDevicesChanged();
  return devices;
}

/** Another server, or another device, can bring other suggestions with it. */
export function notifyDevicesChanged() {
  window.dispatchEvent(new Event(devicesChangedEvent));
  notifyReviewQueueChanged();
}

export const renameDevice = (id: string, name: string, root = inApp()) =>
  change("RenameDevice", { id, name }, root);
export const removeDevice = (id: string, root = inApp()) =>
  change("RemoveDevice", { id, name: "" }, root);
export const answerDevicesHere = (root = inApp()) => change("AnswerDevicesHere", undefined, root);
/** The address is only needed for a server on another network. */
export const joinServer = (code: string, address: string, root = inApp()) =>
  change("JoinServer", { code, address }, root);
export const leaveServer = (root = inApp()) => change("LeaveServer", undefined, root);
export const serveFromHere = (root = inApp()) => change("UseThisComputer", undefined, root);

export const openPairing = (root = inApp()) =>
  call("OpenPairing", normalizePairing, undefined, root);
export const loadPairing = (id: string, root = inApp()) =>
  call("GetPairing", normalizePairing, { id }, root);
const nothing = () => true;
export const closePairing = (id: string, root = inApp()) =>
  call("ClosePairing", nothing, { id }, root);
/** Has Windows ask whether devices may reach this computer. */
export const allowDevices = (root = inApp()) => call("AllowDevices", nothing, undefined, root);
