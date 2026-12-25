import { addSource, parseSources, serializeSources, type Source, type Tokens } from "@cadenza/app-state";
import { placeOfSource } from "./newPlace";
import { forgetPageLooks } from "./pageLooks";
import type { PushRoute } from "./push";
import type { DeviceRegistration } from "./pushRegistration";
import type { SecureStoreLike } from "./session";
import { STORE_KEYS, accountKey, deviceKey, shareDestKey, syncNewCopiesKey, tokenKey, WORDS_KEYS } from "./storeKeys";

/**
 * How the phone is signed in to one source: a browser sign-in's rotating
 * tokens, or a session token from a v0.1 server's password login or a Local
 * mode device approval.
 */
export type SourceToken = ({ kind: "app" } & Tokens) | { kind: "password"; token: string; deviceId?: string };

/** A sign-in a sign-out could not end because its server was out of reach: where, the token that ends it, and since when. */
export interface OwedSignOut {
  url: string;
  token: SourceToken;
  since: number;
}

const SOURCES_KEY = STORE_KEYS.sources;
const OWED_KEY = STORE_KEYS.signOutsOwed;
const { legacyServer: SERVER_KEY, legacyToken: TOKEN_KEY, legacyDevice: DEVICE_KEY } = STORE_KEYS;

/** What the phone remembers: the sources and how it is signed in to each. */
export interface SavedSources {
  sources: Source[];
  tokens: Record<string, SourceToken>;
}

function parseToken(text: string | null): SourceToken | null {
  if (!text) return null;
  try {
    const t = JSON.parse(text) as Partial<SourceToken>;
    if (t.kind === "password" && typeof t.token === "string") {
      const out: SourceToken = { kind: "password", token: t.token };
      if (typeof t.deviceId === "string" && t.deviceId) out.deviceId = t.deviceId;
      return out;
    }
    if (t.kind === "app" && typeof t.access === "string" && typeof t.refresh === "string" && typeof t.expiresAt === "number") {
      return { kind: "app", access: t.access, refresh: t.refresh, expiresAt: t.expiresAt };
    }
  } catch {
    // a value written by an older build: treated as signed out
  }
  return null;
}

function parseOwed(text: string | null): OwedSignOut[] {
  if (!text) return [];
  try {
    const list: unknown = JSON.parse(text);
    if (!Array.isArray(list)) return [];
    return list.flatMap((o: Partial<OwedSignOut> | null) => {
      const token = parseToken(JSON.stringify(o?.token ?? null));
      return o && typeof o.url === "string" && typeof o.since === "number" && token ? [{ url: o.url, token, since: o.since }] : [];
    });
  } catch {
    return [];
  }
}

const ROUTES: readonly PushRoute[] = ["relay", "fcm", "expo"];

function parseDevice(text: string | null): DeviceRegistration | null {
  if (!text) return null;
  // Older builds stored only the device id; keep it so the first renewal can add the metadata.
  if (!text.startsWith("{")) return { deviceId: text };
  try {
    const saved = JSON.parse(text) as Partial<DeviceRegistration>;
    if (typeof saved.deviceId !== "string" || !saved.deviceId) return null;
    const registration: DeviceRegistration = { deviceId: saved.deviceId };
    if (saved.route && ROUTES.includes(saved.route)) registration.route = saved.route;
    if (typeof saved.relayServer === "string" && saved.relayServer) registration.relayServer = saved.relayServer;
    if (typeof saved.registeredAt === "number" && Number.isFinite(saved.registeredAt)) registration.registeredAt = saved.registeredAt;
    if (typeof saved.expiresAt === "number" && Number.isFinite(saved.expiresAt)) registration.expiresAt = saved.expiresAt;
    return registration;
  } catch {
    return null;
  }
}

/** The sign-outs no server has heard of yet, kept beside the sources. */
function owedList(store: SecureStoreLike) {
  const owedSignOuts = () => store.getItemAsync(OWED_KEY).then(parseOwed);
  // One change at a time: a sign-out and a retry may come together.
  let queue: Promise<void> = Promise.resolve();
  return {
    owedSignOuts,
    /** Replaces the owed sign-outs with what change makes of them. */
    changeOwedSignOuts(change: (list: OwedSignOut[]) => OwedSignOut[]): Promise<void> {
      const done = queue.then(async () => {
        const next = change(await owedSignOuts());
        if (next.length > 0) await store.setItemAsync(OWED_KEY, JSON.stringify(next));
        else await store.deleteItemAsync(OWED_KEY);
      });
      queue = done.catch(() => undefined);
      return done;
    },
  };
}

/** Hears of a source a person left. What it returns is waited for before anyone else is signed in there. */
type OnLeft = (id: string, ended: boolean) => void | Promise<void>;

/** Waits for each to end, then fails as the first that failed: the sign-in goes also when a listener can't delete its part. */
async function allDone(all: Promise<unknown>[]): Promise<void> {
  await Promise.allSettled(all);
  await Promise.all(all);
}

/** Keeps sources and their tokens in the Keychain (iOS) or Keystore-backed storage (Android). */
export function createSourceStore(store: SecureStoreLike, now: () => number = Date.now) {
  const leftListeners = new Set<OnLeft>();
  const left = (id: string, ended = false) => Promise.all([...leftListeners].map((f) => f(id, ended)));

  /** A v0.1 phone had one server and one token: it becomes the first source. */
  async function migrate(): Promise<SavedSources | null> {
    const [url, token] = await Promise.all([store.getItemAsync(SERVER_KEY), store.getItemAsync(TOKEN_KEY)]);
    if (!url) return null;
    const added = addSource([], url, now());
    if (!added.ok) return null;
    const saved: SavedSources = { sources: added.list, tokens: {} };
    await store.setItemAsync(SOURCES_KEY, serializeSources(added.list));
    if (token) {
      saved.tokens[added.source.id] = { kind: "password", token };
      await store.setItemAsync(tokenKey(added.source.id), JSON.stringify(saved.tokens[added.source.id]));
    }
    const device = await store.getItemAsync(DEVICE_KEY);
    if (device) await store.setItemAsync(deviceKey(added.source.id), device);
    await Promise.all([TOKEN_KEY, DEVICE_KEY].map((k) => store.deleteItemAsync(k)));
    return saved;
  }

  return {
    async load(): Promise<SavedSources> {
      const text = await store.getItemAsync(SOURCES_KEY);
      if (text === null) return (await migrate()) ?? { sources: [], tokens: {} };
      const sources = parseSources(text);
      const tokens: Record<string, SourceToken> = {};
      for (const s of sources) {
        const t = parseToken(await store.getItemAsync(tokenKey(s.id)));
        if (t) tokens[s.id] = t;
      }
      return { sources, tokens };
    },
    saveSources: (list: Source[]) => store.setItemAsync(SOURCES_KEY, serializeSources(list)),
    setToken: (id: string, t: SourceToken) => store.setItemAsync(tokenKey(id), JSON.stringify(t)),
    /** Signs this phone out of one source; the source stays in the list. ended: the server ended the sign-in, not the person. */
    async signOut(id: string, ended = false): Promise<void> {
      // How they wanted web pages shown goes with them; a sign-in the server ended is theirs to come back to.
      const looks = ended ? [] : [forgetPageLooks(store)];
      await allDone([left(id, ended), ...[tokenKey(id), deviceKey(id)].map((k) => store.deleteItemAsync(k)), ...looks]);
    },
    /**
     * Notes the account signing in to a source ("" when the server didn't say). True when someone else may have used
     * the source here before (listed: it was in the list already): how they shared is forgotten, and onLeft hears.
     * Rejects, with the last person still named, when the phone can't delete what they wrote: then nobody may sign in.
     */
    async signedInAs(id: string, account: string, listed: boolean): Promise<boolean> {
      const last = await store.getItemAsync(accountKey(id));
      if (account ? last === account : !last && !listed) return false;
      const someoneElse = !!last || listed;
      // Before the new account is named: closed halfway, the app must not find these words under it.
      if (someoneElse) await left(id);
      // Also of a source that was removed while the phone couldn't delete them.
      await Promise.all(WORDS_KEYS.map((k) => store.deleteItemAsync(k(id))));
      if (account) await store.setItemAsync(accountKey(id), account);
      // Otherwise the last person's name would stay on what this one writes.
      else await store.deleteItemAsync(accountKey(id));
      if (!someoneElse) return false;
      await Promise.all([shareDestKey(id), syncNewCopiesKey(id)].map((k) => store.deleteItemAsync(k)));
      // The last person sent new things here: the next one is asked.
      if ((await store.getItemAsync(STORE_KEYS.newPlace)) === placeOfSource(id)) await store.deleteItemAsync(STORE_KEYS.newPlace);
      return true;
    },
    /**
     * Calls f with each source a person left: signed out, or replaced by someone else. ended: the server ended their
     * sign-in, so they may be back. Returns the unsubscribe.
     */
    onLeft(f: OnLeft): () => void {
      leftListeners.add(f);
      return () => void leftListeners.delete(f);
    },
    ...owedList(store),
    getDevice: (id: string) => store.getItemAsync(deviceKey(id)).then(parseDevice),
    setDevice: (id: string, registration: DeviceRegistration) => store.setItemAsync(deviceKey(id), JSON.stringify(registration)),
    clearDevice: (id: string) => store.deleteItemAsync(deviceKey(id)),
  };
}
export type SourceStore = ReturnType<typeof createSourceStore>;
