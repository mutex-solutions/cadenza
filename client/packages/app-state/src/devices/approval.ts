// Connecting a phone or browser with a code: the new device shows a code and waits until a signed-in one approves or denies it.
import type { DeviceRequestOutput, PendingDevice } from "@cadenza/app-transport/api";
import { ApiError, type Client, PlainError, serverNow, steadyNow } from "@cadenza/app-transport";
import { timeAgo } from "../format.ts";
import { tokenLife } from "../signin/appSignIn.ts";

/** How often the new device asks whether it was approved. */
export const DEVICE_POLL_MS = 2000;

const MAX_LIMITED_POLLS = 5;
/** A phone's browser drops the poll it had in flight while another app is in front: one lost answer is not the end. */
const MAX_OFFLINE_POLLS = 5;

/** Why waiting for approval ended without a sign-in. */
export type DeviceRefusal = "denied" | "expired" | "cancelled";

/** Ends waitForApproval when the request can't succeed any more. */
export class DeviceRefusedError extends PlainError {
  readonly reason: DeviceRefusal;
  constructor(reason: DeviceRefusal) {
    super(refusalText(reason));
    this.name = "DeviceRefusedError";
    this.reason = reason;
  }
}

/** The sign-in an approved device receives, once. A phone on a Public mode server also gets a refresh token. */
export interface DeviceSignIn {
  token: string;
  deviceId: string;
  refreshToken?: string;
  /** When the token runs out, for a token that is renewed: as Tokens has it. */
  expiresAt?: number;
  lasts?: number;
  /** The account it signed in to, on a Public mode server: shown so the person can check it is theirs. */
  account?: string;
}

/** What the new device says about itself when it asks. */
interface DeviceAsk {
  name: string;
  /** This install's id (newInstallId), kept on the device: asking again replaces its earlier request. */
  installId?: string;
  kind?: "phone" | "browser";
}

/** Options for waitForApproval; the defaults wait in real time. */
export interface WaitOptions {
  intervalMs?: number;
  sleep?: (ms: number) => Promise<void>;
  /** A clock that nobody sets, not the time of day. */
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

/** An id for this install, made once and kept: 32 hex characters from the given random bytes. */
export function newInstallId(random: (bytes: number) => Uint8Array): string {
  return Array.from(random(16), (b) => b.toString(16).padStart(2, "0")).join("");
}

/** Asks the server to connect this device, named as the owner will see it. */
export function requestApproval(client: Client, ask: DeviceAsk): Promise<DeviceRequestOutput> {
  const body = { name: ask.name.trim() || "New device" };
  return client.call("trusted-device-request", {
    body: { ...body, ...(ask.installId ? { install_id: ask.installId } : {}), ...(ask.kind ? { kind: ask.kind } : {}) },
  });
}

/**
 * Tells the server this device backed out, so its code can't be approved any more. Best effort: a request the
 * server never hears about still runs out by itself.
 */
export async function cancelApproval(client: Client, req: Pick<DeviceRequestOutput, "request_id" | "secret">): Promise<void> {
  try {
    await client.call("trusted-device-cancel", { params: { id: req.request_id }, body: { secret: req.secret } });
  } catch {
    // Offline or already settled: nothing more to do.
  }
}

/** The groups a source's phones and browsers are listed in, under Devices. */
export type ClientKind = "phone" | "browser";

/**
 * Which group a phone or browser goes in. The phone app says so in its name: its password sign-in is a session like
 * a browser's, and devices approved before kinds have no kind at all. Else the kind decides ("app" on a Public
 * source is the phone app).
 * @internal Exported for its tests.
 */
export function clientKind(d: { kind?: string; name: string }): ClientKind {
  if (d.kind === "phone" || d.kind === "app" || /\(Cadenza app\)$/.test(d.name)) return "phone";
  return "browser";
}

/** Splits phones from browsers, keeping their order. */
export function byClientKind<T extends { kind?: string; name: string }>(list: readonly T[]): Record<ClientKind, T[]> {
  return { phone: list.filter((d) => clientKind(d) === "phone"), browser: list.filter((d) => clientKind(d) === "browser") };
}

const realSleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

/** Polls until the request is approved (its sign-in) or ends (DeviceRefusedError). */
export async function waitForApproval(client: Client, req: DeviceRequestOutput, o: WaitOptions = {}): Promise<DeviceSignIn> {
  const sleep = o.sleep ?? realSleep;
  const now = o.now ?? steadyNow;
  // A server from before 0.3.23 says only until when, by a clock that this device's may not agree with. It answers "expired" itself.
  const end = req.expires_in === undefined ? Infinity : now() + req.expires_in * 1000;
  let limited = 0;
  let offline = 0;
  for (;;) {
    if (o.cancelled?.()) throw new DeviceRefusedError("cancelled");
    if (now() >= end) throw new DeviceRefusedError("expired");
    let out;
    try {
      out = await client.call("trusted-device-poll", { params: { id: req.request_id }, body: { secret: req.secret } });
      limited = 0;
      offline = 0;
    } catch (err) {
      if (err instanceof ApiError && err.offline && ++offline <= MAX_OFFLINE_POLLS) {
        await sleep(o.intervalMs ?? DEVICE_POLL_MS);
        continue;
      }
      // Wait out a rate limit as long as the server asks, a few times in a row at most.
      if (!(err instanceof ApiError) || !err.rateLimited || ++limited > MAX_LIMITED_POLLS) throw err;
      await sleep(Math.max((err.retryAfter ?? 60) * 1000, o.intervalMs ?? DEVICE_POLL_MS));
      continue;
    }
    // A poll in flight when the person cancelled must not sign in after all.
    if (o.cancelled?.()) throw new DeviceRefusedError("cancelled");
    if (out.status === "approved" && out.token) {
      const signIn: DeviceSignIn = { token: out.token, deviceId: out.device_id ?? "", ...(out.account ? { account: out.account } : {}) };
      return out.refresh_token
        ? { ...signIn, refreshToken: out.refresh_token, ...tokenLife({ ...out, expires: out.expires ?? 0 }, client.baseUrl) }
        : signIn;
    }
    if (out.status === "denied" || out.status === "expired") throw new DeviceRefusedError(out.status);
    await sleep(o.intervalMs ?? DEVICE_POLL_MS);
  }
}

/** How a waiting device reads on a trusted one. */
export function pendingLine(p: Pick<PendingDevice, "name" | "code">): string {
  return `${p.name} wants to connect and shows code ${p.code}.`;
}

/** What to check before approving: what kind of device asked, when, and from which address. */
export function pendingDetail(p: Pick<PendingDevice, "kind" | "where" | "created_at">, now: number = serverNow()): string {
  const asked = `${p.kind === "phone" ? "Phone" : "Browser"} · asked ${ago(p.created_at, now)}`;
  return p.where ? `${asked} · from ${p.where}` : asked;
}

/**
 * What the person approving can trust, because the server saw it rather than the new device saying so: what kind of
 * device asked, how long ago and from which address.
 */
export function approveFacts(p: Pick<PendingDevice, "kind" | "where" | "created_at">, now: number = serverNow()): string {
  const asked = `This server saw a ${p.kind === "phone" ? "phone" : "browser"} ask ${ago(p.created_at, now)}`;
  return p.where ? `${asked}, from ${p.where}.` : `${asked}.`;
}

function ago(ms: number, now: number): string {
  const t = timeAgo(ms, now);
  if (t === "now") return "just now";
  return /^\d{4}-/.test(t) ? `on ${t}` : `${t} ago`;
}
