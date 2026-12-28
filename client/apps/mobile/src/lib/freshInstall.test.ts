import { describe, expect, it } from "vitest";
import { forgetEarlierInstall, type InstallMarker } from "./freshInstall";
import { loadChoice } from "./prefs";
import type { SecureStoreLike } from "./session";
import { createSourceStore } from "./sourceStore";
import { PER_SOURCE_KEYS, STORE_KEYS, tokenKey } from "./storeKeys";

function memStore(initial: Record<string, string> = {}, failDelete = false) {
  const data = new Map(Object.entries(initial));
  const store: SecureStoreLike = {
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => void data.set(k, v),
    deleteItemAsync: async (k) => {
      if (failDelete) throw new Error("locked");
      data.delete(k);
    },
  };
  return { store, data };
}

function memMarker(present: boolean) {
  const m = { present };
  const marker: InstallMarker = { has: async () => m.present, set: async () => void (m.present = true) };
  return { marker, m };
}

const SOURCES = [
  { id: "home.lan_7380", name: "Home", url: "http://home.lan:7380", addedAt: 1 },
  { id: "cadenza.mutex.solutions", name: "Mutex", url: "https://cadenza.mutex.solutions", addedAt: 2 },
];

/** A store holding every key the app writes, as an earlier install would leave it. */
function earlierInstall() {
  const initial: Record<string, string> = Object.fromEntries(Object.values(STORE_KEYS).map((k) => [k, "x"]));
  initial[STORE_KEYS.sources] = JSON.stringify(SOURCES);
  initial[STORE_KEYS.welcome] = "later";
  for (const s of SOURCES) for (const key of PER_SOURCE_KEYS) initial[key(s.id)] = JSON.stringify({ kind: "password", token: "old" });
  initial["someone.else"] = "kept";
  return memStore(initial);
}

describe("forgetEarlierInstall", () => {
  it("on a fresh install wipes every key an earlier install left, so the app opens on the Welcome", async () => {
    const { store, data } = earlierInstall();
    const { marker, m } = memMarker(false);
    expect(await forgetEarlierInstall(store, marker)).toBe(true);
    expect([...data.keys()]).toEqual(["someone.else"]);
    expect(m.present).toBe(true);
    // What decides the first screen: no sources, and Not now not chosen.
    expect((await createSourceStore(store).load()).sources).toEqual([]);
    expect(await loadChoice(store, STORE_KEYS.welcome, "show", ["show", "later"])).toBe("show");
  });

  it("covers every fixed key and every per-source key, including ones added to the lists later", async () => {
    const { store, data } = earlierInstall();
    await forgetEarlierInstall(store, memMarker(false).marker);
    for (const k of Object.values(STORE_KEYS)) expect(data.has(k), k).toBe(false);
    for (const s of SOURCES) for (const key of PER_SOURCE_KEYS) expect(data.has(key(s.id)), key(s.id)).toBe(false);
  });

  it("keeps everything on an update (the marker is there)", async () => {
    const { store, data } = earlierInstall();
    const before = new Map(data);
    expect(await forgetEarlierInstall(store, memMarker(true).marker)).toBe(false);
    expect(data).toEqual(before);
    expect((await createSourceStore(store).load()).sources).toHaveLength(2);
  });

  it("runs only once: the next launch keeps what this install saved", async () => {
    const { store, data } = earlierInstall();
    const { marker } = memMarker(false);
    await forgetEarlierInstall(store, marker);
    await store.setItemAsync(STORE_KEYS.sources, JSON.stringify(SOURCES.slice(0, 1)));
    expect(await forgetEarlierInstall(store, marker)).toBe(false);
    expect(data.has(STORE_KEYS.sources)).toBe(true);
  });

  it("leaves the marker unset when the wipe fails, so the next launch tries again", async () => {
    const { store } = memStore({ [STORE_KEYS.sources]: JSON.stringify(SOURCES) }, true);
    const { marker, m } = memMarker(false);
    await expect(forgetEarlierInstall(store, marker)).rejects.toThrow("locked");
    expect(m.present).toBe(false);
  });
});

it("a fresh install has forgotten the computers whose words were compared, and only them", async () => {
  const pins = [`${"cadenza.key-pin."}o_1.m_1`, `${"cadenza.key-pin."}o_2.m_1`];
  const { store, data } = memStore({
    [STORE_KEYS.keyPins]: JSON.stringify([...pins, "someone.else", 7]),
    ...Object.fromEntries([...pins, "someone.else"].map((k) => [k, "kept"])),
  });
  await forgetEarlierInstall(store, memMarker(false).marker);
  expect([...data.keys()]).toEqual(["someone.else"]);
});

it("a fresh install wipes the rest when the list of computers can't be read", async () => {
  for (const raw of ["", "{", "null", '{"a":1}']) {
    const { store, data } = memStore({ [STORE_KEYS.keyPins]: raw, [STORE_KEYS.sources]: JSON.stringify(SOURCES) });
    expect(await forgetEarlierInstall(store, memMarker(false).marker)).toBe(true);
    expect([...data.keys()]).toEqual([]);
  }
});

it("a fresh install has none of what the last person wrote", async () => {
  const words = SOURCES.flatMap((s) => [`cadenza.unsent.${s.id}`, `cadenza.unsaved-canvas.${s.id}`]);
  const { store, data } = memStore({
    [STORE_KEYS.sources]: JSON.stringify(SOURCES),
    ...Object.fromEntries(words.map((k) => [k, "old words"])),
  });
  await forgetEarlierInstall(store, memMarker(false).marker);
  expect(words.filter((k) => data.has(k))).toEqual([]);
});

it("a wipe that was cut short still finds the computers whose words were compared at the next start", async () => {
  const pin = "cadenza.key-pin.o_1.m_1";
  const { store, data } = memStore({ [STORE_KEYS.keyPins]: JSON.stringify([pin]), [pin]: "kept" });
  const { marker, m } = memMarker(false);
  // The phone refuses this one delete, or the app ends before it.
  const cut: SecureStoreLike = {
    ...store,
    deleteItemAsync: (k) => (k === pin ? Promise.reject(new Error("locked")) : store.deleteItemAsync(k)),
  };
  await expect(forgetEarlierInstall(cut, marker)).rejects.toThrow("locked");
  expect(m.present).toBe(false);
  expect(await forgetEarlierInstall(store, marker)).toBe(true);
  expect([...data.keys()]).toEqual([]);
});

it("a wipe that was cut short still finds every sign-in at the next start", async () => {
  for (const kept of SOURCES.map((s) => tokenKey(s.id))) {
    const { store, data } = earlierInstall();
    const { marker } = memMarker(false);
    const cut: SecureStoreLike = {
      ...store,
      deleteItemAsync: (k) => (k === kept ? Promise.reject(new Error("locked")) : store.deleteItemAsync(k)),
    };
    await expect(forgetEarlierInstall(cut, marker)).rejects.toThrow("locked");
    expect(data.has(kept)).toBe(true);
    expect(await forgetEarlierInstall(store, marker)).toBe(true);
    expect([...data.keys()]).toEqual(["someone.else"]);
  }
});
