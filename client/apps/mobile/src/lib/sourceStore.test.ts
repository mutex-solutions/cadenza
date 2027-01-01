import { describe, expect, it, vi } from "vitest";
import { addSource, serializeSources } from "@cadenza/app-state";
import { placeOfSource } from "./newPlace";
import type { SecureStoreLike } from "./session";
import { createSourceStore, devicesOf } from "./sourceStore";
import {
  STORE_KEYS,
  staysHere,
  tokenKey,
  accountKey,
  notesFeatureKey,
  notifySettingsKey,
  shareDestKey,
  signInKey,
  syncNewCopiesKey,
  unsavedCanvasKey,
  unsentKey,
} from "./storeKeys";

const { sources: SOURCES_KEY, legacyServer: SERVER_KEY, legacyToken: TOKEN_KEY, legacyDevice: DEVICE_KEY } = STORE_KEYS;

function memStore(init: Record<string, string> = {}): SecureStoreLike & { data: Map<string, string> } {
  const data = new Map(Object.entries(init));
  return {
    data,
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => void data.set(k, v),
    deleteItemAsync: async (k) => void data.delete(k),
  };
}

describe("source store", () => {
  it("starts empty on a new phone", async () => {
    expect(await createSourceStore(memStore()).load()).toEqual({ sources: [], tokens: {} });
  });

  it("turns a v0.1 phone's one server into the first source, keeping its login and device", async () => {
    const mem = memStore({ [SERVER_KEY]: "https://cz.example.com", [TOKEN_KEY]: "tok", [DEVICE_KEY]: "dev1" });
    const store = createSourceStore(mem, () => 1000);
    const saved = await store.load();
    expect(saved.sources).toHaveLength(1);
    const id = saved.sources[0]?.id ?? "";
    expect(saved.tokens[id]).toEqual({ kind: "password", token: "tok" });
    expect(await store.getDevice(id)).toEqual({ deviceId: "dev1" });
    expect(mem.data.has(TOKEN_KEY)).toBe(false);
    expect(mem.data.has(SOURCES_KEY)).toBe(true);
    expect(await store.load()).toEqual(saved);
  });

  it("keeps a token per source and forgets one on sign-out", async () => {
    const mem = memStore();
    const store = createSourceStore(mem);
    const a = addSource([], "https://a.example.com", 1);
    if (!a.ok) throw new Error(a.error);
    const b = addSource(a.list, "https://b.example.com:8443", 2);
    if (!b.ok) throw new Error(b.error);
    await store.saveSources(b.list);
    await store.setToken(a.source.id, { kind: "app", access: "acc", refresh: "ref", expiresAt: 99, lasts: 900 });
    await store.setToken(b.source.id, { kind: "password", token: "p", deviceId: "dv_1" });
    let saved = await store.load();
    expect(saved.tokens[a.source.id]).toEqual({ kind: "app", access: "acc", refresh: "ref", expiresAt: 99, lasts: 900 });
    expect(saved.tokens[b.source.id]).toEqual({ kind: "password", token: "p", deviceId: "dv_1" });
    for (const k of mem.data.keys()) expect(k).toMatch(/^[A-Za-z0-9._-]+$/);
    await store.signOut(b.source.id);
    saved = await store.load();
    expect(saved.tokens[b.source.id]).toBeUndefined();
    expect(saved.sources).toHaveLength(2);
  });

  it("has one queue for each source's push registration, whoever asks for it", async () => {
    const store = createSourceStore(memStore());
    const home = devicesOf(store, "home");
    await home.set({ deviceId: "d1" });
    expect(await devicesOf(store, "home").get()).toEqual({ deviceId: "d1" });
    expect(devicesOf(store, "home").queue).toBe(home.queue);
    expect(devicesOf(store, "work").queue).not.toBe(home.queue);
  });

  it("keeps a push registration's route, relay server and expiry, and reads older id-only records", async () => {
    const mem = memStore();
    const store = createSourceStore(mem);
    const source = "home";
    await store.setDevice(source, {
      deviceId: "d1",
      route: "relay",
      relayServer: "s".repeat(43),
      registeredAt: 1000,
      expiresAt: 2000,
      keys: true,
    });
    expect(await store.getDevice(source)).toEqual({
      deviceId: "d1",
      route: "relay",
      relayServer: "s".repeat(43),
      registeredAt: 1000,
      expiresAt: 2000,
      keys: true,
    });
    mem.data.set(`cadenza.device.${source}`, "old-device");
    expect(await store.getDevice(source)).toEqual({ deviceId: "old-device" });
    mem.data.set(`cadenza.device.${source}`, "{broken");
    expect(await store.getDevice(source)).toBeNull();
    mem.data.set(`cadenza.device.${source}`, '{"deviceId":""}');
    expect(await store.getDevice(source)).toBeNull();
  });

  it("treats a damaged token as signed out", async () => {
    const mem = memStore();
    const store = createSourceStore(mem);
    const a = addSource([], "https://a.example.com", 1);
    if (!a.ok) throw new Error(a.error);
    await store.saveSources(a.list);
    for (const bad of ["not json", '{"kind":"app","access":"x"}', '{"kind":"other"}']) {
      mem.data.set(`cadenza.token.${a.source.id.replace(/[^A-Za-z0-9._-]/g, "_")}`, bad);
      expect((await store.load()).tokens).toEqual({});
    }
  });
});

describe("who signs in to a source", () => {
  function setup() {
    const mem = memStore({
      [shareDestKey("home")]: "links.example",
      [syncNewCopiesKey("home")]: "1",
      [STORE_KEYS.newPlace]: placeOfSource("home"),
    });
    const store = createSourceStore(mem);
    const left: string[] = [];
    store.onLeft((id) => void left.push(id));
    return { mem, store, left };
  }

  it("keeps how the same person shares, and forgets it for someone else", async () => {
    const { mem, store, left } = setup();
    expect(await store.signedInAs("home", "ana", false)).toBe(false);
    expect(await store.signedInAs("home", "ana", true)).toBe(false);
    expect(mem.data.get(shareDestKey("home"))).toBe("links.example");
    expect(mem.data.get(STORE_KEYS.newPlace)).toBe(placeOfSource("home"));
    expect(left).toEqual([]);
    expect(await store.signedInAs("home", "ben", true)).toBe(true);
    expect(mem.data.has(STORE_KEYS.newPlace)).toBe(false);
    expect(mem.data.has(shareDestKey("home"))).toBe(false);
    expect(mem.data.has(syncNewCopiesKey("home"))).toBe(false);
    expect(left).toEqual(["home"]);
    expect(await store.signedInAs("home", "ben", true)).toBe(false);
  });

  it("keeps where new notes go when somebody else signs in to another source", async () => {
    const { mem, store } = setup();
    await store.signedInAs("work", "ana", false);
    expect(await store.signedInAs("work", "ben", true)).toBe(true);
    expect(mem.data.get(STORE_KEYS.newPlace)).toBe(placeOfSource("home"));
  });

  it("takes a listed source whose last person isn't known, and a sign-in that can't be named, for someone else", async () => {
    const { store, left } = setup();
    expect(await store.signedInAs("home", "ana", true)).toBe(true);
    expect(await store.signedInAs("home", "", true)).toBe(true);
    expect(left).toEqual(["home", "home"]);
  });

  it("doesn't take the person before one it can't name for the one who is there now", async () => {
    const { mem, store, left } = setup();
    await store.signedInAs("home", "ana", false);
    await store.signedInAs("home", "", true);
    expect(mem.data.has(accountKey("home"))).toBe(false);
    expect(await store.signedInAs("home", "ana", true)).toBe(true);
    expect(left).toEqual(["home", "home"]);
  });

  it("takes the person before a sign-in that can't be named for someone else when they come back", async () => {
    const { mem, store } = setup();
    expect(await store.signedInAs("home", "ana", true)).toBe(true);
    expect(await store.signedInAs("home", "", true)).toBe(true);
    // What the unnamed person chose must not be there for Ana.
    mem.data.set(syncNewCopiesKey("home"), "1");
    expect(await store.signedInAs("home", "ana", true)).toBe(true);
    expect(mem.data.has(syncNewCopiesKey("home"))).toBe(false);
  });

  it("forgets whether the server has notes with a sign-out and for someone else, not with a sign-in that ran out", async () => {
    const { mem, store } = setup();
    const kept = () => mem.data.has(notesFeatureKey("home"));
    await store.signedInAs("home", "ana", false);
    mem.data.set(notesFeatureKey("home"), "1");
    mem.data.set(notesFeatureKey("work"), "1");
    await store.signOut("home", true);
    await store.signedInAs("home", "ana", true);
    expect(kept()).toBe(true);
    await store.signedInAs("home", "ben", true);
    expect(kept()).toBe(false);
    mem.data.set(notesFeatureKey("home"), "1");
    await store.signOut("home");
    expect(kept()).toBe(false);
    expect(mem.data.has(notesFeatureKey("work"))).toBe(true);
  });

  it("says when a person signed out, until told to stop", async () => {
    const { store, left } = setup();
    const heard: [string, boolean][] = [];
    const stop = store.onLeft((id, ended) => void heard.push([id, ended]));
    await store.signOut("home");
    await store.signOut("home", true);
    stop();
    await store.signOut("work");
    expect(heard).toEqual([
      ["home", false],
      ["home", true],
    ]);
    expect(left).toEqual(["home", "home", "work"]);
  });
});

describe("words of the last person, when someone else signs in", () => {
  const words = [unsentKey("home"), unsavedCanvasKey("home")];
  function setup() {
    const mem = memStore({ [accountKey("home")]: "ana", [words[0]!]: "Ana's note", [words[1]!]: "Ana's canvas" });
    return { mem, store: createSourceStore(mem) };
  }

  it("are gone before the new account is named, also with nobody listening yet", async () => {
    const { mem, store } = setup();
    let release = () => {};
    const held = new Promise<void>((done) => (release = done));
    const remove = mem.deleteItemAsync;
    mem.deleteItemAsync = async (k) => {
      if (words.includes(k)) await held;
      await remove(k);
    };
    const signedIn = store.signedInAs("home", "ben", true);
    await new Promise((r) => setTimeout(r, 0));
    // The app closed now would open as Ana's.
    expect(mem.data.get(accountKey("home"))).toBe("ana");
    release();
    expect(await signedIn).toBe(true);
    expect(mem.data.get(accountKey("home"))).toBe("ben");
    expect(words.filter((k) => mem.data.has(k))).toEqual([]);
  });

  it("are waited for by whoever keeps them in memory", async () => {
    const { mem, store } = setup();
    let release = () => {};
    store.onLeft(() => new Promise<void>((done) => (release = done)));
    const signedIn = store.signedInAs("home", "ben", true);
    await new Promise((r) => setTimeout(r, 0));
    expect(mem.data.get(accountKey("home"))).toBe("ana");
    release();
    expect(await signedIn).toBe(true);
  });

  it("stop the sign-in when the phone can't delete them", async () => {
    const { mem, store } = setup();
    mem.deleteItemAsync = () => Promise.reject(new Error("locked"));
    await expect(store.signedInAs("home", "ben", true)).rejects.toThrow("locked");
    expect(mem.data.get(accountKey("home"))).toBe("ana");
  });

  it("are deleted also where nobody is known to have been", async () => {
    const { mem, store } = setup();
    mem.data.delete(accountKey("home"));
    expect(await store.signedInAs("home", "ben", false)).toBe(false);
    expect(words.filter((k) => mem.data.has(k))).toEqual([]);
  });

  it("stay for the same person", async () => {
    const { mem, store } = setup();
    await store.signedInAs("home", "ana", true);
    expect(words.filter((k) => mem.data.has(k))).toEqual(words);
  });
});

it("gives each person's sign-in an id of its own, which one that only ran out keeps", async () => {
  const mem = memStore();
  const store = createSourceStore(mem);
  const ids: (string | undefined)[] = [];
  const signIn = async (who: string) => {
    await store.signedInAs("a", who, ids.length > 0);
    ids.push(mem.data.get(signInKey("a")));
  };
  await signIn("ana");
  await store.signOut("a", true);
  await signIn("ana");
  await signIn("ben");
  await store.signOut("a");
  await signIn("ben");
  expect(ids.every(Boolean)).toBe(true);
  expect(ids[1]).toBe(ids[0]);
  expect(new Set(ids).size).toBe(3);
});

describe("notifications of a source whose sign-in ended", () => {
  const signedOutWith = async (who: string, ended: boolean) => {
    const mem = memStore();
    const store = createSourceStore(mem);
    await store.signedInAs("a", who, false);
    await store.setDevice("a", { deviceId: "d1", route: "relay" });
    await store.signOut("a", ended);
    return { store, mem };
  };

  it.each([true, false])("are wanted again by the same person (ended by the server: %s)", async (ended) => {
    const { store } = await signedOutWith("ana", ended);
    expect(await store.getDevice("a")).toBeNull();
    await store.signOut("a"); // once more, as after a sign-out nobody noticed
    await store.signedInAs("a", "ana", true);
    expect(await store.wantsDevice("a")).toBe(true);
    await store.setDevice("a", { deviceId: "d2" });
    expect(await store.wantsDevice("a")).toBe(false);
  });

  it("are not wanted by somebody else, nor where they were off", async () => {
    const { store } = await signedOutWith("ana", true);
    await store.signedInAs("a", "ben", true);
    expect(await store.wantsDevice("a")).toBe(false);
    await store.signOut("a");
    await store.signedInAs("a", "ben", true);
    expect(await store.wantsDevice("a")).toBe(false);
  });
});

it("writes no token of an earlier sign-in after the next one's", async () => {
  const mem = memStore();
  let free = () => {};
  const slow = new Promise<void>((r) => (free = r));
  const store = createSourceStore({
    ...mem,
    setItemAsync: async (k, v) => {
      if (v.includes("first")) await slow;
      mem.data.set(k, v);
    },
  });
  const first = store.setToken("a", { kind: "password", token: "first" });
  const next = store.setToken("a", { kind: "password", token: "next" });
  free();
  await Promise.all([first, next]);
  expect([...mem.data.values()].join()).toContain("next");
});

it("keeps tokens and queued sign-outs on this phone", () => {
  expect(staysHere(tokenKey("a"))).toBe(true);
  expect(staysHere(STORE_KEYS.signOutsOwed)).toBe(true);
});

it("writes the existing sign-in once with this phone's protection", async () => {
  const mem = memStore();
  const a = addSource([], "https://a.example.com", 1);
  if (!a.ok) throw new Error(a.error);
  await createSourceStore(mem).saveSources(a.list);
  const key = tokenKey(a.source.id);
  const token = { kind: "app", access: "acc", refresh: "ref", expiresAt: 99 };
  mem.data.set(key, JSON.stringify(token));
  const writes: string[] = [];
  mem.setItemAsync = async (k, v) => {
    if (k === key) writes.push(v);
    mem.data.set(k, v);
  };
  for (let i = 0; i < 2; i++) expect((await createSourceStore(mem).load()).tokens[a.source.id]).toEqual(token);
  expect(writes).toEqual([JSON.stringify(token)]);
});

it("asks for what doesn't depend on another answer at once, as the library shows only after it", async () => {
  const mem = memStore();
  const a = addSource([], "https://a.example.com", 1);
  if (!a.ok) throw new Error(a.error);
  const b = addSource(a.list, "https://b.example.com", 2);
  if (!b.ok) throw new Error(b.error);
  const before = createSourceStore(mem);
  await before.saveSources(b.list);
  await before.setToken(a.source.id, { kind: "password", token: "a" });
  await before.setToken(b.source.id, { kind: "password", token: "b" });
  await before.load();
  // Each round of answers comes only once nothing more is asked for.
  const rounds: string[][] = [];
  let answers: (() => void)[] = [];
  const store = createSourceStore({
    ...mem,
    getItemAsync: (k) => {
      if (!answers.length) {
        rounds.push([]);
        setTimeout(() => {
          const now = answers;
          answers = [];
          now.forEach((answer) => answer());
        }, 0);
      }
      rounds.at(-1)?.push(k);
      return new Promise((done) => answers.push(() => done(mem.data.get(k) ?? null)));
    },
  });
  const saved = await store.load();
  expect(Object.keys(saved.tokens)).toEqual([a.source.id, b.source.id]);
  expect(rounds).toEqual([
    [SOURCES_KEY, STORE_KEYS.tokensLocal],
    [tokenKey(a.source.id), tokenKey(b.source.id)],
  ]);
});

it("opens signed in when the phone can't say whether the sign-ins were protected, and protects them the next time", async () => {
  const mem = memStore();
  const a = addSource([], "https://a.example.com", 1);
  if (!a.ok) throw new Error(a.error);
  await createSourceStore(mem).saveSources(a.list);
  await createSourceStore(mem).setToken(a.source.id, { kind: "password", token: "a" });
  const get = mem.getItemAsync;
  mem.getItemAsync = (k) => (k === STORE_KEYS.tokensLocal ? Promise.reject(new Error("locked")) : get(k));
  expect((await createSourceStore(mem).load()).tokens[a.source.id]).toEqual({ kind: "password", token: "a" });
  expect(mem.data.has(STORE_KEYS.tokensLocal)).toBe(false);
  mem.getItemAsync = get;
  await createSourceStore(mem).load();
  expect(mem.data.get(STORE_KEYS.tokensLocal)).toBe("2");
});

it("writes everything that stays on this phone once more, also on a phone that did so for its sign-ins only", async () => {
  const a = addSource([], "https://a.example.com", 1);
  if (!a.ok) throw new Error(a.error);
  const { id } = a.source;
  const kept = {
    [tokenKey(id)]: JSON.stringify({ kind: "password", token: "a" }),
    [accountKey(id)]: "ana",
    [notifySettingsKey(id)]: "{}",
    [STORE_KEYS.recent]: "[]",
    [STORE_KEYS.legacyToken]: "old",
  };
  for (const sources of [serializeSources(a.list), undefined]) {
    const mem = memStore({
      ...kept,
      ...(sources ? { [SOURCES_KEY]: sources } : {}),
      [STORE_KEYS.tokensLocal]: "1",
      [STORE_KEYS.look]: "{}",
    });
    const written: string[] = [];
    const set = mem.setItemAsync;
    mem.setItemAsync = async (k, v) => (written.push(k), set(k, v));
    await createSourceStore(mem).load();
    const own = sources ? Object.keys(kept) : [STORE_KEYS.recent, STORE_KEYS.legacyToken];
    expect(written).toEqual(expect.arrayContaining(own));
    expect(written).not.toContain(STORE_KEYS.look);
    for (const k of own) expect(mem.data.get(k)).toBe(kept[k]);
    written.length = 0;
    await createSourceStore(mem).load();
    expect(written).toEqual([]);
  }
});

describe("a phone set up from a backup, which has no account ids", () => {
  /** The phone after a restore: what stays on the old phone is missing. */
  async function restored() {
    const mem = memStore();
    await createSourceStore(mem).signedInAs("home", "ana", false);
    for (const k of [...mem.data.keys()]) if (staysHere(k)) mem.data.delete(k);
    expect([...mem.data.values()].join()).not.toContain("ana");
    const store = createSourceStore(mem);
    const left: string[] = [];
    store.onLeft((id) => void left.push(id));
    return { mem, store, left };
  }

  it("knows the same person again, so their notes stay", async () => {
    const { mem, store, left } = await restored();
    const was = mem.data.get(signInKey("home"));
    expect(await store.signedInAs("home", "ana", true)).toBe(false);
    expect(left).toEqual([]);
    expect(mem.data.get(signInKey("home"))).toBe(was);
    expect(mem.data.get(accountKey("home"))).toBe("ana");
  });

  it("takes anybody else for someone else", async () => {
    const { store, left } = await restored();
    expect(await store.signedInAs("home", "ben", true)).toBe(true);
    expect(left).toEqual(["home"]);
    expect(await store.signedInAs("home", "ana", true)).toBe(true);
  });

  it("knows the person of an earlier version too, once this one has run", async () => {
    const a = addSource([], "https://a.example.com", 1);
    if (!a.ok) throw new Error(a.error);
    const { id } = a.source;
    const mem = memStore({ [SOURCES_KEY]: serializeSources(a.list), [accountKey(id)]: "ana", [STORE_KEYS.tokensLocal]: "1" });
    await createSourceStore(mem).load();
    mem.data.delete(accountKey(id));
    expect(await createSourceStore(mem).signedInAs(id, "ana", true)).toBe(false);
  });
});

describe("Allow notifications", () => {
  it("off keeps what each source had, through a sign-out and a restart, until the person says on", async () => {
    const mem = memStore();
    const store = createSourceStore(mem);
    await store.setDevice("a", { deviceId: "d1" });
    await store.setNotifyAnswer("b", "off");
    await store.setNotificationsOff(true);
    await devicesOf(store, "a").pause();
    await store.signOut("a");
    const again = createSourceStore(mem);
    expect(await devicesOf(again, "a").paused()).toBe(true);
    expect(await again.getDevice("a")).toBeNull();
    expect(await again.notifyKept("a")).toEqual({ record: "wanted", answer: null });
    expect(await again.notifyKept("b")).toEqual({ record: null, answer: "off" });
    await again.setNotificationsOff(false);
    expect(await again.notificationsOff()).toBe(false);
  });

  it("keeps the last tests, the newest first", async () => {
    const store = createSourceStore(memStore());
    for (let at = 1; at <= 20; at++) await store.addNotificationTests([{ source: "a", name: "Home", at, is: "arrived" }]);
    const kept = await store.notificationTests();
    expect(kept[0]?.at).toBe(20);
    expect(kept.length).toBeLessThan(20);
  });
});

describe("reading ahead, before anything shows", () => {
  async function phone() {
    const mem = memStore();
    const a = addSource([], "https://a.example.com", 1);
    if (!a.ok) throw new Error(a.error);
    const before = createSourceStore(mem);
    await before.saveSources(a.list);
    await before.setToken(a.source.id, { kind: "password", token: "a" });
    await before.load();
    return { mem, id: a.source.id };
  }

  it("answers the first load with what was read then, and reads again for the next", async () => {
    const { mem, id } = await phone();
    const get = vi.spyOn(mem, "getItemAsync");
    const store = createSourceStore(mem);
    store.readAhead();
    await vi.waitFor(() => expect(get).toHaveBeenCalledTimes(3));
    const saved = await store.load();
    expect(saved.tokens[id]).toEqual({ kind: "password", token: "a" });
    expect(get).toHaveBeenCalledTimes(3);
    await store.saveSources([]);
    expect((await store.load()).sources).toEqual([]);
  });

  it("reads once more when the phone couldn't read that early", async () => {
    const { mem, id } = await phone();
    const get = vi.spyOn(mem, "getItemAsync").mockRejectedValueOnce(new Error("locked"));
    const store = createSourceStore(mem);
    store.readAhead();
    await vi.waitFor(() => expect(get).toHaveBeenCalledTimes(2));
    expect((await store.load()).tokens[id]).toEqual({ kind: "password", token: "a" });
  });
});

describe("the notification settings a server hasn't taken", () => {
  const owing = async () => {
    const mem = memStore();
    const store = createSourceStore(mem);
    await store.signedInAs("a", "ana", false);
    await store.changeNotifySettings("a", store.signInOf("a"), () => ({ owed: { quiet: { on: false } } }));
    return { mem, store };
  };

  it("wait through a restart and a sign-in that only ran out", async () => {
    const { mem, store } = await owing();
    await store.signOut("a", true);
    await store.signedInAs("a", "ana", true);
    expect(await createSourceStore(mem).notifySettings("a")).toEqual({ owed: { quiet: { on: false } } });
  });

  it("go with the person: when they sign out, and before somebody else signs in", async () => {
    const left = await owing();
    await left.store.signOut("a");
    expect(await left.store.notifySettings("a")).toEqual({});
    const { store } = await owing();
    const anas = store.signInOf("a");
    await store.signOut("a", true);
    await store.signedInAs("a", "ben", true);
    // An answer still on its way for the one before.
    await store.changeNotifySettings("a", anas, () => ({ owed: { question: false } }));
    expect(await store.notifySettings("a")).toEqual({});
  });
});
