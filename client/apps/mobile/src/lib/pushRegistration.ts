/** Push registration for one source, including automatic relay-handle renewal. */
import {
  RELAY_HANDLE_RENEW_BEFORE_MS,
  RELAY_HANDLE_TTL_MS,
  relayDeviceToken,
  relayHandleRequest,
  relayProbeUrl,
  type PhoneOS,
} from "@cadenza/app-state";
import { askKeys, askKeysAgain, keysKnown } from "@cadenza/app-state/keys/switch";
import { S } from "@cadenza/strings";
import { ApiError, goneIsDone, withTimeLimit, type Client, PlainError } from "@cadenza/app-transport";
import type { PushConfig } from "@cadenza/app-transport/api";
import { choosePushRoute, type PushRoute } from "./push";
import { shortHash } from "./shortHash";
import { OVER } from "./signInOver";

/** How this phone registered for notifications with one source; no push token or handle is kept. */
export interface DeviceRegistration {
  deviceId: string;
  /** The route it registered with; absent in records saved before routes were kept. */
  route?: PushRoute;
  /** The relay's id for this source, so a relay push tap can find its source. */
  relayServer?: string;
  /** Names on notifications still on screen from this account's earlier registrations. */
  previousRelayServers?: string[];
  /** When the relay handle was minted (Unix ms). */
  registeredAt?: number;
  /** When the relay handle expires (Unix ms); only relay handles expire. */
  expiresAt?: number;
  /** Tells whether the phone's push token is still the registered one (shortHash); absent in older records. */
  tokenHash?: string;
  /** The source knows that this phone shows requests for keys; absent when it wasn't told so. */
  keys?: true;
  /** Made by an earlier sign-in of the same person: it is made anew, as the server ends it with that sign-in. */
  earlier?: true;
}

/** Where the phone keeps its push registration for one source. */
export interface DeviceRegistrations {
  get(): Promise<DeviceRegistration | null>;
  set(registration: DeviceRegistration): Promise<void>;
  /** The person turned notifications off, here or on another device. */
  clear(): Promise<void>;
  /** The server dropped this phone and doesn't say why: not taken for the person's wish. */
  forget(): Promise<void>;
  /** Whether notifications were on when the sign-in ended and the same person is back: they are registered again. */
  wanted(): Promise<boolean>;
  /** Allow notifications is off on this phone: nothing is registered, whatever the person chose for this source. */
  paused(): Promise<boolean>;
  /** The server no longer has this phone; it is registered again once notifications are allowed. */
  pause(): Promise<void>;
  /** Whether the sign-in these are for is still the one the source has. Whatever is done after it ended would be the next one's. */
  still(): boolean;
  /** What stands for the stored record: whoever works with it waits in one line, also when the source's client was replaced. */
  readonly queue: object;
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

type Going = Pick<PushRegistrationDeps, "devices">;

/** Goes on only for the sign-in the work began under. */
function goOn({ devices }: Going): undefined {
  if (!devices.still()) throw new PlainError(OVER);
}

/** Waits for one step of the work. Another sign-in may be there by then: nothing more is done for this one. */
async function step<T>(d: Going, work: Promise<T>): Promise<T> {
  const got = await work;
  goOn(d);
  return got;
}

/** Takes a device off the server, asked as the request leaves whether the sign-in is still there. */
const remove = (d: Going & Pick<PushRegistrationDeps, "client">, id: string) =>
  d.client.call("device-remove", { params: { id }, last: () => goOn(d) });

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

/** Operations on one stored registration run one at a time, so renewal, enable, disable and a tap can't interleave. */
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

/** Waits for what is under way with this phone's registration, such as the renewal when the app comes back. */
export const registrationRests = (devices: DeviceRegistrations): Promise<void> => serialize(devices.queue, async () => undefined);

/** Asks for permission, gets this phone's push token for the route the server offers, and registers it there. */
export function enablePushNotifications(d: PushRegistrationDeps): Promise<DeviceRegistration> {
  return serialize(d.devices.queue, () => enablePushNotificationsNow(d));
}

async function enablePushNotificationsNow(d: PushRegistrationDeps): Promise<DeviceRegistration> {
  const cfg = await step(d, d.client.call("push-config"));
  const pick = choosePushRoute(cfg.providers, d.os, d.hasExpoProject);
  if (pick.route === null) throw new PlainError(pick.reason);
  await step(d, d.askPermission());
  return registerRoute(d, cfg, pick.route, await step(d, d.devices.get()));
}

/**
 * Renews a saved registration without prompting when the relay handle is due, the phone's push token changed, the server
 * reported it gone, the same person signed in again, or the server began or stopped to offer keys for agents since; a
 * phone the owner removed elsewhere counts as turned off, and one the server lost is registered again. While
 * notifications are not allowed on this phone, the server is told to stop instead.
 */
export function ensurePushRegistration(d: PushRegistrationDeps): Promise<DeviceRegistration | null> {
  return serialize(d.devices.queue, () => ensurePushRegistrationNow(d));
}

async function ensurePushRegistrationNow(d: PushRegistrationDeps): Promise<DeviceRegistration | null> {
  const saved = await step(d, d.devices.get());
  if (await step(d, d.devices.paused())) {
    if (saved) {
      await goneIsDone(remove(d, saved.deviceId));
      await d.devices.pause();
    }
    return null;
  }
  if (!(saved || (await step(d, d.devices.wanted()))) || !(await step(d, d.hasPermission()))) return null;
  if (!saved) return registerAgain(d, null);
  if (saved.earlier) return registerAgain(d, saved);
  const status = await step(d, serverStatus(d, saved));
  if (status.missing === "lost") return registerAgain(d, saved);
  if (status.missing === "removed" || status.missing === "unknown") {
    await (status.missing === "removed" ? d.devices.clear() : d.devices.forget());
    return null;
  }
  const route = saved.route ?? routeFromProvider(status.provider);
  if (!route) return null;
  const current = route === saved.route ? saved : { ...saved, route };
  const renewal = needsRenewal(current, d.now(), status.missing === "gone") || (await step(d, tokenChanged(d, current, route)));
  const backfill = route === "relay" && !current.relayServer;
  await step(d, askKeysAgain(d.client));
  /** Whether the source knows from this phone what holds now. */
  const told = () => (keysKnown(d.client, d.client.baseUrl) ?? !!saved.keys) === !!saved.keys;
  if (!renewal && !backfill && told()) {
    if (route !== saved.route) await d.devices.set(current);
    return current;
  }
  const cfg = await step(d, d.client.call("push-config"));
  if (!cfg.providers.includes(route)) {
    if (route !== saved.route) await d.devices.set(current);
    return current;
  }
  if (!renewal && told()) {
    const updated = cfg.relay_server ? { ...current, relayServer: cfg.relay_server } : current;
    if (updated !== current || route !== saved.route) await d.devices.set(updated);
    return updated;
  }
  return registerRoute(d, cfg, route, current);
}

/** Registers a phone whose person is back. While the server offers no way to reach it, it stays wanted. */
async function registerAgain(d: PushRegistrationDeps, old: DeviceRegistration | null): Promise<DeviceRegistration | null> {
  const cfg = await step(d, d.client.call("push-config"));
  const { route } = choosePushRoute(cfg.providers, d.os, d.hasExpoProject);
  return route === null ? null : registerRoute(d, cfg, route, old);
}

/** Google and Apple replace a phone's token now and then: pushes to the old one are lost. */
async function tokenChanged(d: PushRegistrationDeps, saved: DeviceRegistration, route: PushRoute): Promise<boolean> {
  if (!saved.tokenHash) return false;
  // A phone that can't say its token now keeps what it has; the next start asks again.
  const token = await d.nativeToken(route).catch(() => null);
  return token !== null && shortHash(token) !== saved.tokenHash;
}

/**
 * The relay server id for one source: from its saved push registration, or
 * from push-config when the record predates the id. A missing id is written
 * back to the registration without re-minting the handle.
 */
export async function relayServerOf(client: Client, devices: DeviceRegistrations): Promise<string | undefined> {
  const saved = await devices.get();
  if (saved?.relayServer) return saved.relayServer;
  const relayServer = (await client.call("push-config")).relay_server;
  // Added to what is saved by then: this phone may have registered anew meanwhile. Who asked doesn't wait for that.
  if (saved && relayServer) void serialize(devices.queue, () => addRelayServer(devices, relayServer)).catch(() => undefined);
  return relayServer;
}

async function addRelayServer(devices: DeviceRegistrations, relayServer: string): Promise<void> {
  const saved = await devices.get();
  if (!saved || saved.relayServer || (saved.route !== "relay" && saved.route !== undefined)) return;
  await devices.set({ ...saved, relayServer });
}

interface ServerStatus {
  /**
   * Why the server's list doesn't have this phone. gone: its push address had ended. lost: the server doesn't know it, as
   * after an older backup. removed: the person did it on another device. unknown: the server no longer says.
   */
  missing?: "gone" | "lost" | "removed" | "unknown";
  provider?: string;
}

/** How many lines the server's notification log gives; a shorter one is complete. */
const LOG_LINES = 100;

async function serverStatus(d: PushRegistrationDeps, saved: DeviceRegistration): Promise<ServerStatus> {
  const { deviceId } = saved;
  const list = await step(d, d.client.call("devices"));
  const active = list.devices.find((x) => x.id === deviceId);
  if (active) return { provider: active.provider };
  const log = (await step(d, d.client.call("notifications"))).items;
  const failed = log.find((n) => n.device === deviceId && n.status === "failed" && isGoneError(n.error));
  if (failed) return { missing: "gone", provider: failed.provider };
  // The server keeps what it knows of a phone it no longer sends to: removing that one again changes nothing.
  const known = await remove(d, deviceId).then(
    () => true,
    (err: unknown) => {
      if (err instanceof ApiError && err.status === 404) return false;
      throw err;
    },
  );
  if (!known) return { missing: "lost" };
  // The line that says "gone" may have left the log. A push address that is still good had no reason to go.
  return { missing: log.length < LOG_LINES || (await addressStillGood(d, saved)) ? "removed" : "unknown" };
}

async function addressStillGood(d: PushRegistrationDeps, saved: DeviceRegistration): Promise<boolean> {
  if (!saved.route || !saved.tokenHash || (saved.expiresAt !== undefined && d.now() >= saved.expiresAt)) return false;
  const token = await d.nativeToken(saved.route).catch(() => null);
  return token !== null && shortHash(token) === saved.tokenHash;
}

function isGoneError(error: string | undefined): boolean {
  return typeof error === "string" && error.includes(GONE_ERROR_MARKER);
}

function routeFromProvider(provider: string | undefined): PushRoute | undefined {
  return provider === "relay" || provider === "fcm" || provider === "expo" ? provider : undefined;
}

/** Whether the source says that it can send to this kind of phone. One that doesn't answer hasn't said so. */
export async function canSendToPhone(d: Pick<PushRegistrationDeps, "client" | "os" | "hasExpoProject">): Promise<boolean> {
  const cfg = await d.client.call("push-config").catch(() => null);
  return !!cfg && choosePushRoute(cfg.providers, d.os, d.hasExpoProject).route !== null;
}

/** Stops notifications to this phone from one source, clearing the saved registration only once the server confirms. */
export function disablePushRegistration(d: Pick<PushRegistrationDeps, "client" | "devices">): Promise<void> {
  return serialize(d.devices.queue, () => disablePushRegistrationNow(d));
}

async function disablePushRegistrationNow(d: Pick<PushRegistrationDeps, "client" | "devices">): Promise<void> {
  const registration = await step(d, d.devices.get());
  if (!registration) return;
  await goneIsDone(remove(d, registration.deviceId));
  await d.devices.clear();
}

async function registerRoute(
  d: PushRegistrationDeps,
  cfg: PushConfig,
  route: PushRoute,
  old: DeviceRegistration | null,
): Promise<DeviceRegistration> {
  const native = await step(d, d.nativeToken(route));
  const minted = route === "relay" ? await step(d, mintRelayHandle(d, cfg, native)) : { token: native, mintedAt: d.now() };
  // Asked last: getting the token may take a while. At the start of the app the source may have said nothing yet; then
  // it is asked where this phone said before that it shows keys.
  await step(d, askKeysAgain(d.client));
  const known = () => keysKnown(d.client, d.client.baseUrl);
  if (known() === undefined && old?.keys) await step(d, askKeys(d.client));
  // Chosen as the request leaves: it may wait for a check of the connection or a fresh token. What was sent is saved.
  let told: { keys?: true } = {};
  let key: string | undefined;
  const out = await d.client.call("device-register", {
    body: { provider: route, token: minted.token, name: d.deviceName },
    last: () => {
      goOn(d);
      key = keyOf(d.client);
      return (told = known() ? { keys: true } : {});
    },
  });
  if (!d.devices.still()) {
    // Nobody here knows of this device: it is taken back while the key it was registered with is still in use. After
    // that the server ends it with its sign-in.
    if (key && key === keyOf(d.client)) await d.client.call("device-remove", { params: { id: out.device_id } }).catch(() => undefined);
    goOn(d);
  }
  const registered = {
    ...registrationOf(out.device_id, route, minted.mintedAt, cfg.relay_server),
    tokenHash: shortHash(native),
    ...told,
  };
  await d.devices.set(registered);
  // Best effort: an expired handle's device is already disabled.
  if (old && old.deviceId !== registered.deviceId) await remove(d, old.deviceId).catch(() => undefined);
  return registered;
}

/** The key the source's requests carry now. */
const keyOf = (client: Client): string | undefined => client.authHeaders().Authorization;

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
  if (!req) throw new PlainError("This server's push relay is not set up.");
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
    throw new PlainError(S.notifications.relayUnreachable);
  }
  if (!res.ok) throw new PlainError(`The push relay refused this phone (${res.status}). Try again later.`);
  return { token: relayDeviceToken(answer), mintedAt: d.now() };
}

/** nopush: the server has no way to reach this kind of phone. relay: the official relay can't be reached from here. */
export type PushProblem = "nopush" | "relay";

/** Why this phone can't be registered for notifications with a source, or null when it can. */
export async function phonePushProblem(
  d: Pick<PushRegistrationDeps, "client" | "fetch" | "os" | "hasExpoProject">,
): Promise<PushProblem | null> {
  let cfg: PushConfig;
  try {
    cfg = await d.client.call("push-config");
  } catch {
    return null;
  }
  const pick = choosePushRoute(cfg.providers, d.os, d.hasExpoProject);
  if (pick.route === null) return "nopush";
  const url = relayProbeUrl(cfg);
  if (!url) return null;
  const ok = await withTimeLimit(RELAY_LIMIT_MS, (signal) => d.fetch(url, { method: "GET", signal })).then(
    (res) => res.ok,
    () => false,
  );
  return ok ? null : "relay";
}
