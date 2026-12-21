// Local mode device approval: a new device shows a code and waits until a trusted one approves or denies it.
import type { DeviceRequestOutput, PendingDevice, TrustedDevice } from "@cadenza/app-transport/api";
import { ApiError, type Client } from "@cadenza/app-transport";
import { timeAgo } from "../format.ts";

/** How often the new device asks whether it was approved. */
export const DEVICE_POLL_MS = 2000;

const MAX_LIMITED_POLLS = 5;

/** Why waiting for approval ended without a sign-in. */
export type DeviceRefusal = "denied" | "expired" | "cancelled";

/** Ends waitForApproval when the request can't succeed any more. */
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

/** What the new device says when approval ends without a sign-in. */
export function refusalText(reason: DeviceRefusal): string {
  if (reason === "denied") return "The request was denied. Ask again if that was a mistake.";
  if (reason === "expired") return "The code expired. Ask again for a new one.";
  return "Stopped waiting for approval.";
}

/** Asks the server to connect this device, named as the owner will see it; kind puts it under Phones or Browsers. */
export function requestApproval(client: Client, name: string, kind: ClientKind): Promise<DeviceRequestOutput> {
  return client.call("trusted-device-request", { body: { name: name.trim() || "New device", kind } });
}

/** The groups a source's phones and browsers are listed in, under Clients. */
export type ClientKind = "phone" | "browser";

/**
 * Which group a phone or browser goes in: the kind it stated ("app" on a Public source is the phone app), else a
 * guess from its name for devices approved before kinds.
 * @internal Exported for its tests.
 */
export function clientKind(d: { kind?: string; name: string }): ClientKind {
  if (d.kind === "phone" || d.kind === "app") return "phone";
  if (d.kind === "browser") return "browser";
  return /\(Cadenza app\)$/.test(d.name) ? "phone" : "browser";
}

/** Splits phones from browsers, keeping their order. */
export function byClientKind<T extends { kind?: string; name: string }>(list: readonly T[]): Record<ClientKind, T[]> {
  return { phone: list.filter((d) => clientKind(d) === "phone"), browser: list.filter((d) => clientKind(d) === "browser") };
}

const realSleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

/** Polls until the request is approved (its sign-in) or ends (DeviceRefusedError). */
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
      // Wait out a rate limit as long as the server asks, a few times in a row at most.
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

/** How a waiting device reads on a trusted one. */
export function pendingLine(p: Pick<PendingDevice, "name" | "code">): string {
  return `${p.name} wants to connect and shows code ${p.code}.`;
}

function ago(ms: number, now: number): string {
  const t = timeAgo(ms, now);
  if (t === "now") return "just now";
  return /^\d{4}-/.test(t) ? `on ${t}` : `${t} ago`;
}

/** The detail under an approved device's name. */
export function trustedLine(d: Pick<TrustedDevice, "created_at" | "last_seen_at">, now: number = Date.now()): string {
  const added = `approved ${ago(d.created_at, now)}`;
  return d.last_seen_at ? `${added} · last seen ${ago(d.last_seen_at, now)}` : added;
}
