/** Push registration for one source, including automatic relay-handle renewal. */
import {
  RELAY_HANDLE_RENEW_BEFORE_MS,
  RELAY_HANDLE_TTL_MS,
  relayDeviceToken,
  relayHandleRequest,
  relayProbeUrl,
  type PhoneOS,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ApiError, withTimeLimit, type Client } from "@cadenza/app-transport";
import type { PushConfig } from "@cadenza/app-transport/api";
import { choosePushRoute, type PushRoute } from "./push";

/** How this phone registered for notifications with one source; no push token or handle is kept. */
export interface DeviceRegistration {
  deviceId: string;
  /** The route it registered with; absent in records saved before routes were kept. */
  route?: PushRoute;
  /** The relay's id for this source, so a relay push tap can find its source. */
  relayServer?: string;
  /** When the relay handle was minted (Unix ms). */
  registeredAt?: number;
  /** When the relay handle expires (Unix ms); only relay handles expire. */
  expiresAt?: number;
}

/** Where the phone keeps its push registration for one source. */
export interface DeviceRegistrations {
  get(): Promise<DeviceRegistration | null>;
  set(registration: DeviceRegistration): Promise<void>;
  clear(): Promise<void>;
}

/** What push registration needs from the phone and the source; tests supply fakes. */
export interface PushRegistrationDeps {
  client: Client;
  devices: DeviceRegistrations;
  now: () => number;
  os: PhoneOS;
  hasExpoProject: boolean;
  deviceName: string;
  fetch: typeof fetch;
  askPermission: () => Promise<void>;
  hasPermission: () => Promise<boolean>;
  nativeToken: (route: PushRoute) => Promise<string>;
}

/** How long the push relay has to answer. */
const RELAY_LIMIT_MS = 30_000;

/** The server's notification log says this when a provider (the relay, for an expired handle) answered 410 Gone. */
const GONE_ERROR_MARKER = "no longer registered";

/** @internal Exported for its tests. Whether a registration should be minted again: relay renewal window, legacy record, or server-reported gone. */
export function needsRenewal(reg: DeviceRegistration, now: number, gone = false): boolean {
  if (gone) return true;
  if (reg.route !== "relay") return false;
  if (reg.expiresAt === undefined) return true;
  return now >= reg.expiresAt - RELAY_HANDLE_RENEW_BEFORE_MS;
}

/** Operations for one source run one at a time, so renewal, enable and disable can't interleave. */
const queues = new WeakMap<object, Promise<void>>();

function serialize<T>(key: object, work: () => Promise<T>): Promise<T> {
  const previous = queues.get(key) ?? Promise.resolve();
  const result = previous.then(work, work);
  queues.set(
    key,
    result.then(
      () => undefined,
      () => undefined,
    ),
  );
  return result;
}

/** Asks for permission, gets this phone's push token for the route the server offers, and registers it there. */
export function enablePushNotifications(d: PushRegistrationDeps): Promise<DeviceRegistration> {
  return serialize(d.client, () => enablePushNotificationsNow(d));
}

async function enablePushNotificationsNow(d: PushRegistrationDeps): Promise<DeviceRegistration> {
  const cfg = await d.client.call("push-config");
  const pick = choosePushRoute(cfg.providers, d.os, d.hasExpoProject);
  if (pick.route === null) throw new Error(pick.reason);
  await d.askPermission();
  return registerRoute(d, cfg, pick.route, await d.devices.get());
}

/**
 * Renews a saved registration without prompting when the relay handle is due or the server reported it gone; a
 * phone the owner removed elsewhere is forgotten, not re-added.
 */
export function ensurePushRegistration(d: PushRegistrationDeps): Promise<DeviceRegistration | null> {
  return serialize(d.client, () => ensurePushRegistrationNow(d));
}

async function ensurePushRegistrationNow(d: PushRegistrationDeps): Promise<DeviceRegistration | null> {
  const saved = await d.devices.get();
  if (!saved || !(await d.hasPermission())) return null;
  const status = await serverStatus(d.client, saved.deviceId);
  if (!status.active && !status.gone) {
    // The owner removed this phone elsewhere; respect that instead of re-adding it.
    await d.devices.clear();
    return null;
  }
  const route = saved.route ?? routeFromProvider(status.provider);
  if (!route) return null;
  const current = route === saved.route ? saved : { ...saved, route };
  const renewal = needsRenewal(current, d.now(), status.gone);
  const backfill = route === "relay" && !current.relayServer;
  if (!renewal && !backfill) {
    if (route !== saved.route) await d.devices.set(current);
    return current;
  }
  const cfg = await d.client.call("push-config");
  if (!cfg.providers.includes(route)) {
    if (route !== saved.route) await d.devices.set(current);
    return current;
  }
  if (!renewal) {
    const updated = cfg.relay_server ? { ...current, relayServer: cfg.relay_server } : current;
    if (updated !== current || route !== saved.route) await d.devices.set(updated);
    return updated;
  }
  return registerRoute(d, cfg, route, current);
}

/**
 * The relay server id for one source: from its saved push registration, or
 * from push-config when the record predates the id. A missing id is written
 * back to the registration without re-minting the handle.
 */
export async function relayServerOf(client: Client, devices: DeviceRegistrations): Promise<string | undefined> {
  const saved = await devices.get();
  if (saved?.relayServer) return saved.relayServer;
  const cfg = await client.call("push-config");
  const relayServer = cfg.relay_server;
  if (saved && relayServer && (saved.route === "relay" || saved.route === undefined)) {
    await devices.set({ ...saved, relayServer });
  }
  return relayServer;
}

interface ServerStatus {
  active: { id: string; provider: string } | null;
  gone: boolean;
  provider?: string;
}

async function serverStatus(client: Client, deviceId: string): Promise<ServerStatus> {
  const list = await client.call("devices");
  const active = list.devices.find((x) => x.id === deviceId) ?? null;
  if (active) return { active, gone: false, provider: active.provider };
  const log = await client.call("notifications");
  const failed = log.items.find((n) => n.device === deviceId && n.status === "failed" && isGoneError(n.error));
  if (!failed) return { active: null, gone: false };
  return { active: null, gone: true, provider: failed.provider };
}

function isGoneError(error: string | undefined): boolean {
  return typeof error === "string" && error.includes(GONE_ERROR_MARKER);
}

function routeFromProvider(provider: string | undefined): PushRoute | undefined {
  return provider === "relay" || provider === "fcm" || provider === "expo" ? provider : undefined;
}

/** Stops notifications to this phone from one source, clearing the saved registration only once the server confirms. */
export function disablePushRegistration(d: Pick<PushRegistrationDeps, "client" | "devices">): Promise<void> {
  return serialize(d.client, () => disablePushRegistrationNow(d));
}

async function disablePushRegistrationNow(d: Pick<PushRegistrationDeps, "client" | "devices">): Promise<void> {
  const registration = await d.devices.get();
  if (!registration) return;
  try {
    await d.client.call("device-remove", { params: { id: registration.deviceId } });
  } catch (err) {
    if (!(err instanceof ApiError && (err.status === 404 || err.kind === "not_found"))) throw err;
  }
  await d.devices.clear();
}

async function registerRoute(
  d: PushRegistrationDeps,
  cfg: PushConfig,
  route: PushRoute,
  old: DeviceRegistration | null,
): Promise<DeviceRegistration> {
  const native = await d.nativeToken(route);
  const minted = route === "relay" ? await mintRelayHandle(d, cfg, native) : { token: native, mintedAt: d.now() };
  const out = await d.client.call("device-register", {
    body: { provider: route, token: minted.token, name: d.deviceName },
  });
  const registered = registrationOf(out.device_id, route, minted.mintedAt, cfg.relay_server);
  await d.devices.set(registered);
  if (old && old.deviceId !== registered.deviceId) await removeDevice(d.client, old.deviceId);
  return registered;
}

function registrationOf(deviceId: string, route: PushRoute, registeredAt: number, relayServer?: string): DeviceRegistration {
  if (route !== "relay") return { deviceId, route, registeredAt };
  return {
    deviceId,
    route,
    ...(relayServer ? { relayServer } : {}),
    registeredAt,
    expiresAt: registeredAt + RELAY_HANDLE_TTL_MS,
  };
}

async function mintRelayHandle(
  d: PushRegistrationDeps,
  cfg: PushConfig,
  native: string,
): Promise<{ token: { handle: string }; mintedAt: number }> {
  const req = relayHandleRequest(cfg, d.os, native);
  if (!req) throw new Error("This server's push relay is not set up.");
  let res: Response;
  let answer: unknown;
  try {
    [res, answer] = await withTimeLimit(RELAY_LIMIT_MS, async (signal) => {
      const r = await d.fetch(req.url, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(req.body),
        signal,
      });
      return [r, r.ok ? await r.json() : undefined] as const;
    });
  } catch {
    // Say so in plain words, not the raw fetch error.
    throw new Error(S.notifications.relayUnreachable);
  }
  if (!res.ok) throw new Error(`The push relay refused this phone (${res.status}). Try again later.`);
  return { token: relayDeviceToken(answer), mintedAt: d.now() };
}

/** Drops the device whose handle was replaced; best effort because an expired handle's device is already disabled. */
async function removeDevice(client: Client, deviceId: string): Promise<void> {
  await client.call("device-remove", { params: { id: deviceId } }).catch(() => undefined);
}

/**
 * Why this phone can't get notifications from a source, or null when it can: the server has no way to reach this kind
 * of phone, or the official relay can't be reached. Settings says it instead of offering a switch that fails.
 */
export async function phonePushProblem(
  d: Pick<PushRegistrationDeps, "client" | "fetch" | "os" | "hasExpoProject">,
): Promise<string | null> {
  let cfg: PushConfig;
  try {
    cfg = await d.client.call("push-config");
  } catch {
    return null;
  }
  const pick = choosePushRoute(cfg.providers, d.os, d.hasExpoProject);
  if (pick.route === null) return pick.reason;
  const url = relayProbeUrl(cfg);
  if (!url) return null;
  const ok = await withTimeLimit(RELAY_LIMIT_MS, (signal) => d.fetch(url, { method: "GET", signal })).then(
    (res) => res.ok,
    () => false,
  );
  return ok ? null : S.notifications.relayUnreachable;
}
