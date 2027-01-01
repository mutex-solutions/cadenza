import { addSource, parseSources, serializeSources, type Source, type Tokens } from "@cadenza/app-state";
import { sha256Hex } from "@cadenza/app-transport";
import { everyKey } from "./freshInstall";
import { placeOfSource } from "./newPlace";
import { parseNotifyAnswer, type NotifyAnswer, type NotifyKept } from "./notifyAsk";
import { parseTests, TESTS_KEPT, type TestDone } from "./recentNotifications";
import { parseKeptNotify, type KeptNotify } from "./keptNotify";
import type { PushRoute } from "./push";
import type { DeviceRegistration, DeviceRegistrations } from "./pushRegistration";
import type { SecureStoreLike } from "./session";
import {
  STORE_KEYS,
  accountKey,
  deviceKey,
  notesFeatureKey,
  notifyKey,
  notifySettingsKey,
  personKey,
  serverKey,
  shareDestKey,
  signInKey,
  staysHere,
  syncNewCopiesKey,
  tokenKey,
  WORDS_KEYS,
} from "./storeKeys";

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
      return {
        kind: "app",
        access: t.access,
        refresh: t.refresh,
        expiresAt: t.expiresAt,
        ...(typeof t.lasts === "number" ? { lasts: t.lasts } : {}),
      };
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
    if (Array.isArray(saved.previousRelayServers))
      registration.previousRelayServers = saved.previousRelayServers.filter((name) => typeof name === "string" && name);
    if (typeof saved.registeredAt === "number" && Number.isFinite(saved.registeredAt)) registration.registeredAt = saved.registeredAt;
    if (typeof saved.expiresAt === "number" && Number.isFinite(saved.expiresAt)) registration.expiresAt = saved.expiresAt;
    if (typeof saved.tokenHash === "string" && saved.tokenHash) registration.tokenHash = saved.tokenHash;
    if (saved.keys === true) registration.keys = true;
    if (saved.earlier === true) registration.earlier = true;
    return registration;
  } catch {
    return null;
  }
}

/** Kept in place of a registration whose sign-in ended: notifications were on. Older apps read it as no registration. */
const WANTED = JSON.stringify({ deviceId: "", wanted: true });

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
type OnLeft = (id: string, ended: boolean, replaced: boolean) => void | Promise<void>;

/** Waits for each to end, then fails as the first that failed: the sign-in goes also when a listener can't delete its part. */
async function allDone(all: Promise<unknown>[]): Promise<void> {
  await Promise.allSettled(all);
  await Promise.all(all);
}

/** Writes each source's token in order: one of an earlier sign-in must not land after the next one's. */
function tokenWrites(store: SecureStoreLike) {
  const writing = new Map<string, Promise<void>>();
  const inOrder = (id: string, write: () => Promise<void>): Promise<void> => {
    const done = (writing.get(id) ?? Promise.resolve()).catch(() => undefined).then(write);
    writing.set(id, done);
    return done;
  };
  return {
    serverOf: async (id: string) => {
      await writing.get(id)?.catch(() => undefined);
      return store.getItemAsync(serverKey(id));
    },
    rememberServer: (id: string, server: string, firstOnly = false) =>
      inOrder(id, async () => {
        if (firstOnly && (await store.getItemAsync(serverKey(id)))) return;
        await store.setItemAsync(serverKey(id), server);
      }),
    setToken: (id: string, t: SourceToken) => inOrder(id, () => store.setItemAsync(tokenKey(id), JSON.stringify(t))),
    dropToken: (id: string) => inOrder(id, () => store.deleteItemAsync(tokenKey(id))),
  };
}

/** From here on what is kept for the source is another person's, or the same one's after a sign-out. */
const newSignIn = (store: SecureStoreLike, id: string) => store.setItemAsync(signInKey(id), Math.random().toString(36).slice(2));

/** The same person signed in without signing out first: the server ends this registration with the sign-in it came from. */
async function ofEarlierSignIn(store: SecureStoreLike, id: string): Promise<void> {
  const device = parseDevice(await store.getItemAsync(deviceKey(id)));
  if (device) await store.setItemAsync(deviceKey(id), JSON.stringify({ ...device, earlier: true } satisfies DeviceRegistration));
}

/** The same person's sign-in goes on under its id; after a sign-out, or an older version, it gets one. */
async function hasSignIn(store: SecureStoreLike, id: string): Promise<void> {
  if (!(await store.getItemAsync(signInKey(id)))) await newSignIn(store, id);
}

/** What stands for an account in a backup: another value each time, and the account can't be read from it. */
async function markOf(account: string, salt = Math.random().toString(36).slice(2)): Promise<string> {
  return `${salt}.${await sha256Hex(new TextEncoder().encode(`${salt}\n${account}`))}`;
}

/** Whether account is the one last signed in to the source. A phone set up from a backup knows it by its mark. */
async function samePerson(store: SecureStoreLike, id: string, account: string): Promise<boolean> {
  const [last, mark] = await Promise.all([store.getItemAsync(accountKey(id)), store.getItemAsync(personKey(id))]);
  return last ? last === account : !!mark && mark === (await markOf(account, mark.split(".")[0]));
}

async function sameAccount(store: SecureStoreLike, id: string, other: string): Promise<boolean> {
  const account = await store.getItemAsync(accountKey(id));
  return !!account && (await samePerson(store, other, account));
}

async function nameAccount(store: SecureStoreLike, id: string, account: string): Promise<void> {
  await store.setItemAsync(personKey(id), await markOf(account));
  await store.setItemAsync(accountKey(id), account);
}

/** Writes what stays on this phone once more: an earlier version let a backup take some of it. */
async function keepHere(store: SecureStoreLike, saved: SavedSources, setToken: (id: string, t: SourceToken) => Promise<void>) {
  // In the order of any other change of a sign-in.
  await Promise.all(Object.entries(saved.tokens).map(([id, token]) => setToken(id, token)));
  const done = new Set(Object.keys(saved.tokens).map(tokenKey));
  const rest = (await everyKey(store)).filter((k) => staysHere(k) && !done.has(k));
  await Promise.all(
    rest.map(async (listedKey) => {
      const value = await store.getItemAsync(listedKey);
      if (value !== null) await store.setItemAsync(listedKey, value);
    }),
  );
  for (const { id } of saved.sources) {
    const account = await store.getItemAsync(accountKey(id));
    if (account && !(await store.getItemAsync(personKey(id)))) await nameAccount(store, id, account);
  }
  await store.setItemAsync(STORE_KEYS.tokensLocal, "2");
}

/** A v0.1 phone had one server and one token: it becomes the first source. */
async function migrate(store: SecureStoreLike, now: () => number): Promise<SavedSources | null> {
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

/** What the store holds now. */
async function readSources(
  store: SecureStoreLike,
  now: () => number,
  setToken: (id: string, t: SourceToken) => Promise<void>,
): Promise<SavedSources> {
  // Nothing shows before this: each answer the next question must wait for is time on an empty screen.
  const [text, protectedHere] = await Promise.all([
    store.getItemAsync(SOURCES_KEY),
    // Unknown: keep the sign-ins as they are and ask on the next load.
    store.getItemAsync(STORE_KEYS.tokensLocal).catch(() => "unknown"),
  ]);
  const saved = text === null ? ((await migrate(store, now)) ?? { sources: [], tokens: {} }) : await readTokens(store, text);
  // Expo applies the new Keychain access class on update. Never delete a live sign-in first.
  if (protectedHere !== "2" && protectedHere !== "unknown") {
    // Failed: the sign-ins are kept as they are, and the next load tries again.
    await keepHere(store, saved, setToken).catch(() => undefined);
  }
  return saved;
}

async function readTokens(store: SecureStoreLike, text: string): Promise<SavedSources> {
  const sources = parseSources(text);
  const tokens: Record<string, SourceToken> = {};
  const kept = await Promise.all(sources.map((s) => store.getItemAsync(tokenKey(s.id))));
  sources.forEach((s, i) => {
    const t = parseToken(kept[i] ?? null);
    if (t) tokens[s.id] = t;
  });
  return { sources, tokens };
}

/** Notifications from each source on this phone: its registration and the person's answer. What they mean together: notifyState. */
function notifyRecords(store: SecureStoreLike, signInOf: (id: string) => number) {
  return {
    getDevice: (id: string) => store.getItemAsync(deviceKey(id)).then(parseDevice),
    /** Whether notifications were on here when this person's sign-in ended. */
    wantsDevice: (id: string) => store.getItemAsync(deviceKey(id)).then((d) => d === WANTED),
    async setDevice(id: string, registration: DeviceRegistration): Promise<void> {
      const turn = signInOf(id);
      const old = parseDevice(await store.getItemAsync(deviceKey(id)));
      if (turn !== signInOf(id)) return;
      const names = new Set(old?.previousRelayServers);
      if (old?.relayServer) names.add(old.relayServer);
      if (registration.relayServer) names.delete(registration.relayServer);
      const saved = names.size ? { ...registration, previousRelayServers: [...names] } : registration;
      await store.setItemAsync(deviceKey(id), JSON.stringify(saved));
      // On again: an earlier Not now or Off is over.
      await store.deleteItemAsync(notifyKey(id)).catch(() => undefined);
    },
    /** The person turned notifications off, here or by removing this phone elsewhere. */
    async clearDevice(id: string): Promise<void> {
      await store.setItemAsync(notifyKey(id), "off" satisfies NotifyAnswer).catch(() => undefined);
      await store.deleteItemAsync(deviceKey(id));
    },
    /** Allow notifications is off: the server no longer has this phone, and it is registered again once they are allowed. */
    pauseDevice: (id: string) => store.setItemAsync(deviceKey(id), WANTED),
    /** Whether Allow notifications is off on this phone, whatever each source has. Off stays off until the person says on. */
    notificationsOff: () => store.getItemAsync(STORE_KEYS.notificationsOff).then((v) => v === "1"),
    setNotificationsOff: (off: boolean) =>
      off ? store.setItemAsync(STORE_KEYS.notificationsOff, "1") : store.deleteItemAsync(STORE_KEYS.notificationsOff),
    notificationTests: () => store.getItemAsync(STORE_KEYS.notificationTests).then(parseTests),
    addNotificationTests: async (tests: TestDone[]) =>
      store.setItemAsync(
        STORE_KEYS.notificationTests,
        JSON.stringify([...tests, ...parseTests(await store.getItemAsync(STORE_KEYS.notificationTests))].slice(0, TESTS_KEPT)),
      ),
    /** The registration is no longer good and nobody can say why: not taken for the person's own Off. */
    forgetDevice: (id: string) => store.deleteItemAsync(deviceKey(id)),
    async notifyKept(id: string): Promise<NotifyKept> {
      const [device, answer] = await Promise.all([store.getItemAsync(deviceKey(id)), store.getItemAsync(notifyKey(id))]);
      return { record: device === WANTED ? "wanted" : parseDevice(device) ? "registered" : null, answer: parseNotifyAnswer(answer) };
    },
    setNotifyAnswer: (id: string, answer: NotifyAnswer | null) =>
      answer ? store.setItemAsync(notifyKey(id), answer) : store.deleteItemAsync(notifyKey(id)),
  };
}

/** The notification settings each source had when last seen, and what it hasn't taken yet. One change at a time. */
function notifySettingsKept(store: SecureStoreLike, signInOf: (id: string) => number) {
  type Listener = (id: string, settled: boolean) => void;
  const listeners = new Set<Listener>();
  const queues = new Map<string, Promise<unknown>>();
  const inOrder = <T>(id: string, work: () => Promise<T>): Promise<T> => {
    const done = (queues.get(id) ?? Promise.resolve()).then(work, work);
    queues.set(id, done);
    return done;
  };
  const notifySettings = (id: string) => store.getItemAsync(notifySettingsKey(id)).then(parseKeptNotify);
  return {
    records: {
      notifySettings,
      /** signIn: whose settings these are (signInOf); after that sign-in ended nothing is written. */
      changeNotifySettings: (
        id: string,
        signIn: number,
        change: (kept: KeptNotify) => KeptNotify,
        origin: "local" | "server" = "local",
      ): Promise<KeptNotify> =>
        inOrder(id, async () => {
          const was = await notifySettings(id);
          const next = change(was);
          if (signInOf(id) !== signIn || JSON.stringify(next) === JSON.stringify(was)) return next;
          await store.setItemAsync(notifySettingsKey(id), JSON.stringify(next));
          const settled = origin === "server" && !!was.owed && !next.owed;
          listeners.forEach((f) => f(id, settled));
          return next;
        }),
      /** Settled means a server reply cleared the waiting change, not that the phone discarded it. */
      onNotifySettings(f: Listener): () => void {
        listeners.add(f);
        return () => void listeners.delete(f);
      },
    },
    forget: (id: string) => inOrder(id, () => store.deleteItemAsync(notifySettingsKey(id))),
  };
}

/** Counts the sign-ins and sign-outs of each source, so what belongs to an ended one is known. */
function signInTurns() {
  const turns = new Map<string, number>();
  const signInOf = (id: string) => turns.get(id) ?? 0;
  return { signInOf, nextTurn: (id: string) => void turns.set(id, signInOf(id) + 1) };
}

function readsAhead(read: () => Promise<SavedSources>) {
  let ahead: Promise<SavedSources> | undefined;
  return {
    /** Starts reading now what the next load gives. */
    readAhead(): void {
      ahead = read();
      ahead.catch(() => undefined);
    },
    /** What the phone remembers now; the first load after readAhead gives what that read. */
    load(): Promise<SavedSources> {
      const early = ahead;
      ahead = undefined;
      return early ? early.catch(read) : read();
    },
  };
}

/** Keeps sources and their tokens in the Keychain (iOS) or Keystore-backed storage (Android). */
export function createSourceStore(store: SecureStoreLike, now: () => number = Date.now) {
  const leftListeners = new Set<OnLeft>();
  const left = (id: string, ended = false, replaced = false) => Promise.all([...leftListeners].map((f) => f(id, ended, replaced)));

  const { setToken, dropToken, serverOf, rememberServer } = tokenWrites(store);
  const { signInOf, nextTurn } = signInTurns();
  const settings = notifySettingsKept(store, signInOf);

  return {
    ...readsAhead(() => readSources(store, now, setToken)),
    /** Deletes a sign-in and words still here for a source that isn't in the list: an earlier install or removal left them. */
    forgetLeftovers: (id: string) => allDone([dropToken(id), ...WORDS_KEYS.map((k) => store.deleteItemAsync(k(id)))]),
    saveSources: (list: Source[]) => store.setItemAsync(SOURCES_KEY, serializeSources(list)),
    setToken,
    serverOf,
    rememberServer,
    /** Signs this phone out of one source; the source stays in the list. ended: the server ended the sign-in, not the person. */
    async signOut(id: string, ended = false): Promise<void> {
      nextTurn(id);
      // The server stops the pushes with the sign-in. That they were on is kept for the same person's return.
      const device = store
        .getItemAsync(deviceKey(id))
        .then((d) => (parseDevice(d) ? store.setItemAsync(deviceKey(id), WANTED) : undefined));
      const person = ended ? [] : [...[signInKey(id), notesFeatureKey(id)].map((k) => store.deleteItemAsync(k)), settings.forget(id)];
      await allDone([left(id, ended), dropToken(id), device, ...person]);
    },
    /** Whether account is the one last signed in to the source. */
    isAccount: (id: string, account: string) => samePerson(store, id, account),
    /** Whether both sources are one account, so two addresses of one server. */
    sameAccount: (id: string, other: string) => sameAccount(store, id, other),
    /**
     * Notes the account signing in to a source ("" when the server didn't say). True when someone else may have used
     * the source here before (listed: it was in the list already): how they shared is forgotten, and onLeft hears.
     * Rejects, with the last person still named, when the phone can't delete what they wrote: then nobody may sign in.
     */
    async signedInAs(id: string, account: string, listed: boolean, anotherServer = false): Promise<boolean> {
      nextTurn(id);
      try {
        const last = await store.getItemAsync(accountKey(id));
        if (!anotherServer && (account ? await samePerson(store, id, account) : !last && !listed)) {
          await Promise.all([hasSignIn(store, id), ofEarlierSignIn(store, id)]);
          if (account && !last) await nameAccount(store, id, account);
          return false;
        }
        const someoneElse = !!last || listed;
        // Before the new account is named: closed halfway, the app must not find these words under it.
        if (someoneElse) await left(id, false, true);
        // Also of a source that was removed while the phone couldn't delete them.
        await Promise.all(WORDS_KEYS.map((k) => store.deleteItemAsync(k(id))));
        await newSignIn(store, id);
        if (account) await nameAccount(store, id, account);
        // Otherwise the last person's name would stay on what this one writes.
        else await Promise.all([accountKey(id), personKey(id)].map((k) => store.deleteItemAsync(k)));
        if (!someoneElse) return false;
        const theirs = [notesFeatureKey(id), shareDestKey(id), syncNewCopiesKey(id), deviceKey(id), notifyKey(id)];
        await Promise.all([...theirs.map((k) => store.deleteItemAsync(k)), settings.forget(id)]);
        // The last person sent new things here: the next one is asked.
        if ((await store.getItemAsync(STORE_KEYS.newPlace)) === placeOfSource(id)) await store.deleteItemAsync(STORE_KEYS.newPlace);
        return true;
      } finally {
        // What began meanwhile, with the token of the one before, is not the new one's.
        nextTurn(id);
      }
    },
    /**
     * Calls f with each source a person left: signed out, or replaced by someone else. ended: the server ended their
     * sign-in, so they may be back. replaced: someone else signs in now. Returns the unsubscribe.
     */
    onLeft(f: OnLeft): () => void {
      leftListeners.add(f);
      return () => void leftListeners.delete(f);
    },
    ...owedList(store),
    ...notifyRecords(store, signInOf),
    ...settings.records,
    /** Changes with every sign-in and sign-out of a source. */
    signInOf,
  };
}
export type SourceStore = ReturnType<typeof createSourceStore>;

/** What stands for each source's push registration in a store. */
const registrations = new WeakMap<object, Map<string, object>>();

export type DeviceStore = Pick<
  SourceStore,
  "getDevice" | "setDevice" | "clearDevice" | "forgetDevice" | "wantsDevice" | "pauseDevice" | "notificationsOff" | "signInOf"
>;

/**
 * A source's push registration, for the sign-in it has now: what is written after that one ended is dropped, or it would
 * be the next person's. Everyone who asks for the same source shares its queue, whatever client they have.
 */
export function devicesOf(store: DeviceStore, id: string): DeviceRegistrations {
  const all = registrations.get(store) ?? new Map<string, object>();
  registrations.set(store, all);
  const queue = all.get(id) ?? {};
  all.set(id, queue);
  const signIn = store.signInOf(id);
  const still = () => store.signInOf(id) === signIn;
  const ifStill = async (write: () => Promise<void>) => {
    if (still()) await write();
  };
  return {
    get: () => store.getDevice(id),
    set: (registration) => ifStill(() => store.setDevice(id, registration)),
    clear: () => ifStill(() => store.clearDevice(id)),
    forget: () => ifStill(() => store.forgetDevice(id)),
    wanted: () => store.wantsDevice(id),
    paused: () => store.notificationsOff(),
    pause: () => ifStill(() => store.pauseDevice(id)),
    still,
    queue,
  };
}
