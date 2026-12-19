// Local mode device approval (R67, ADR-0011): a new phone or browser asks to
// connect, shows a code, and waits until a device the owner already trusts
// approves or denies it. Shared by the web and phone apps.
import type { DeviceRequestOutput, PendingDevice, TrustedDevice } from "@cadenza/app-transport/api";
import { ApiError, type Client } from "@cadenza/app-transport";
import { timeAgo } from "../format.ts";

/** How often the new device asks whether it was approved. */
export const DEVICE_POLL_MS = 2000;

/** How many rate-limited polls in a row waitForApproval waits out before it gives up. */
const MAX_LIMITED_POLLS = 5;

/** Why waiting for approval ended without a sign-in. */
export type DeviceRefusal = "denied" | "expired" | "cancelled";

/** DeviceRefusedError ends waitForApproval when the request can't succeed any more. */
export class DeviceRefusedError extends Error {
  readonly reason: DeviceRefusal;
  constructor(reason: DeviceRefusal) {
    super(refusalText(reason));
    this.name = "DeviceRefusedError";
    this.reason = reason;
  }
}

/** The sign-in an approved device receives, once. */
export interface DeviceSignIn {
  token: string;
  deviceId: string;
}

/** Options for waitForApproval; the defaults wait in real time. */
export interface WaitOptions {
  intervalMs?: number;
  sleep?: (ms: number) => Promise<void>;
  now?: () => number;
  /** Polled before each request; true stops with "cancelled". */
  cancelled?: () => boolean;
}

/** refusalText is what the new device says when approval ends without a sign-in. */
export function refusalText(reason: DeviceRefusal): string {
  if (reason === "denied") return "The request was denied. Ask again if that was a mistake.";
  if (reason === "expired") return "The code expired. Ask again for a new one.";
  return "Stopped waiting for approval.";
}

/** requestApproval asks the server to connect this device, named as the owner will see it. */
export function requestApproval(client: Client, name: string): Promise<DeviceRequestOutput> {
  return client.call("trusted-device-request", { body: { name: name.trim() || "New device" } });
}

const realSleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

/** waitForApproval polls until the request is approved (its sign-in) or ends (DeviceRefusedError). */
export async function waitForApproval(client: Client, req: DeviceRequestOutput, o: WaitOptions = {}): Promise<DeviceSignIn> {
  const sleep = o.sleep ?? realSleep;
  const now = o.now ?? Date.now;
  let limited = 0;
  for (;;) {
    if (o.cancelled?.()) throw new DeviceRefusedError("cancelled");
    if (req.expires && now() >= req.expires) throw new DeviceRefusedError("expired");
    let out;
    try {
      out = await client.call("trusted-device-poll", { params: { id: req.request_id }, body: { secret: req.secret } });
      limited = 0;
    } catch (err) {
      // A rate limit is waited out as long as the server asks, a few times
      // in a row at most: the poll never hammers a limit.
      if (!(err instanceof ApiError) || !err.rateLimited || ++limited > MAX_LIMITED_POLLS) throw err;
      await sleep(Math.max((err.retryAfter ?? 60) * 1000, o.intervalMs ?? DEVICE_POLL_MS));
      continue;
    }
    // A poll in flight when the person cancelled must not sign in after all.
    if (o.cancelled?.()) throw new DeviceRefusedError("cancelled");
    if (out.status === "approved" && out.token) return { token: out.token, deviceId: out.device_id ?? "" };
    if (out.status === "denied" || out.status === "expired") throw new DeviceRefusedError(out.status);
    await sleep(o.intervalMs ?? DEVICE_POLL_MS);
  }
}

/** pendingLine is how a waiting device reads on a trusted one. */
export function pendingLine(p: Pick<PendingDevice, "name" | "code">): string {
  return `${p.name} wants to connect and shows code ${p.code}.`;
}

function ago(ms: number, now: number): string {
  const t = timeAgo(ms, now);
  if (t === "now") return "just now";
  return /^\d{4}-/.test(t) ? `on ${t}` : `${t} ago`;
}

/** trustedLine is the detail under an approved device's name. */
export function trustedLine(d: Pick<TrustedDevice, "created_at" | "last_seen_at">, now: number = Date.now()): string {
  const added = `approved ${ago(d.created_at, now)}`;
  return d.last_seen_at ? `${added} · last seen ${ago(d.last_seen_at, now)}` : added;
}
