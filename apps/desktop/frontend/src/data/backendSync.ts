import { notifyReviewQueueChanged } from "./reviewQueue";
import { findWailsMethod, needsApp, unreadableAnswer, type WailsRoot } from "./wailsBridge";

/** How keeping the devices in step stands. */
export interface BackendSyncStatus {
  enabled: boolean;
  /** ZeitBoard's own server on this computer, rather than one elsewhere. */
  here: boolean;
  status: "off" | "connected" | "error";
  serverName: string;
  deviceId: string;
  /** When sync last completed, ISO 8601; absent before the first. */
  lastSyncAt?: string;
  lastError: string;
  pendingPushCount: number;
  pendingErasureCount: number;
  waitingRecordCount: number;
  taskConflictCount: number;
  pushedCount: number;
  pulledCount: number;
}

type UnknownRecord = Record<string, unknown>;

function isRecord(value: unknown): value is UnknownRecord {
  return typeof value === "object" && value !== null;
}

const instant = (value: unknown) =>
  typeof value === "string" && Number.isFinite(Date.parse(value)) ? value : undefined;
const text = (value: unknown) => (typeof value === "string" ? value : "");
const count = (value: unknown) => (typeof value === "number" && Number.isFinite(value) ? value : 0);

export function normalizeBackendSyncStatus(value: unknown): BackendSyncStatus | undefined {
  if (!isRecord(value)) return undefined;
  const enabled = value.enabled === true;
  const status = value.status;
  return {
    enabled,
    here: value.here === true,
    status:
      status === "connected" || status === "error" || status === "off"
        ? status
        : enabled
          ? "error"
          : "off",
    serverName: text(value.serverName),
    deviceId: text(value.deviceId),
    ...(instant(value.lastSyncAt) ? { lastSyncAt: instant(value.lastSyncAt) } : {}),
    lastError: text(value.lastError),
    pendingPushCount: count(value.pendingPushCount),
    pendingErasureCount: count(value.pendingErasureCount),
    waitingRecordCount: count(value.waitingRecordCount),
    taskConflictCount: count(value.taskConflictCount),
    pushedCount: count(value.pushedCount),
    pulledCount: count(value.pulledCount),
  };
}

export async function loadBackendSyncStatus(
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<BackendSyncStatus> {
  const off = normalizeBackendSyncStatus({}) as BackendSyncStatus;
  const method = findWailsMethod(root, ["GetBackendSyncStatus"]);
  return method ? (normalizeBackendSyncStatus(await method()) ?? off) : off;
}

export async function syncNow(
  root: WailsRoot = globalThis as unknown as WailsRoot,
): Promise<BackendSyncStatus> {
  const method = findWailsMethod(root, ["SyncNow"]);
  if (!method) throw new Error(needsApp);
  const status = normalizeBackendSyncStatus(await method());
  if (!status) throw new Error(unreadableAnswer);
  notifyReviewQueueChanged();
  return status;
}
