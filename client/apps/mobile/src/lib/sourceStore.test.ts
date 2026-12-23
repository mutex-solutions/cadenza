import { describe, expect, it } from "vitest";
import { addSource } from "@cadenza/app-state";
import type { SecureStoreLike } from "./session";
import { createSourceStore } from "./sourceStore";
import { STORE_KEYS, shareDestKey, syncNewCopiesKey } from "./storeKeys";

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
    await store.setToken(a.source.id, { kind: "app", access: "acc", refresh: "ref", expiresAt: 99 });
    await store.setToken(b.source.id, { kind: "password", token: "p", deviceId: "dv_1" });
    let saved = await store.load();
    expect(saved.tokens[a.source.id]).toEqual({ kind: "app", access: "acc", refresh: "ref", expiresAt: 99 });
    expect(saved.tokens[b.source.id]).toEqual({ kind: "password", token: "p", deviceId: "dv_1" });
    for (const k of mem.data.keys()) expect(k).toMatch(/^[A-Za-z0-9._-]+$/);
    await store.signOut(b.source.id);
    saved = await store.load();
    expect(saved.tokens[b.source.id]).toBeUndefined();
    expect(saved.sources).toHaveLength(2);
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
    });
    expect(await store.getDevice(source)).toEqual({
      deviceId: "d1",
      route: "relay",
      relayServer: "s".repeat(43),
      registeredAt: 1000,
      expiresAt: 2000,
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
    const mem = memStore({ [shareDestKey("home")]: "links.example", [syncNewCopiesKey("home")]: "1" });
    const store = createSourceStore(mem);
    const left: string[] = [];
    store.onLeft((id) => left.push(id));
    return { mem, store, left };
  }

  it("keeps how the same person shares, and forgets it for someone else", async () => {
    const { mem, store, left } = setup();
    expect(await store.signedInAs("home", "ana", false)).toBe(false);
    expect(await store.signedInAs("home", "ana", true)).toBe(false);
    expect(mem.data.get(shareDestKey("home"))).toBe("links.example");
    expect(left).toEqual([]);
    expect(await store.signedInAs("home", "ben", true)).toBe(true);
    expect(mem.data.has(shareDestKey("home"))).toBe(false);
    expect(mem.data.has(syncNewCopiesKey("home"))).toBe(false);
    expect(left).toEqual(["home"]);
    expect(await store.signedInAs("home", "ben", true)).toBe(false);
  });

  it("takes a listed source whose last person isn't known, and a sign-in that can't be named, for someone else", async () => {
    const { store, left } = setup();
    expect(await store.signedInAs("home", "ana", true)).toBe(true);
    expect(await store.signedInAs("home", "", true)).toBe(true);
    expect(left).toEqual(["home", "home"]);
  });

  it("says when a person signed out, until told to stop", async () => {
    const { store, left } = setup();
    const heard: string[] = [];
    const stop = store.onLeft((id) => heard.push(id));
    await store.signOut("home");
    stop();
    await store.signOut("work");
    expect(heard).toEqual(["home"]);
    expect(left).toEqual(["home", "work"]);
  });
});
