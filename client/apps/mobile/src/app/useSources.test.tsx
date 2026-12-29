// Removing a source ends its sign-in and forgets it on this phone.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { createSourceStore, type OwedSignOut, type SourceStore } from "../lib/sourceStore";
import { accountKey, tokenKey, unsavedCanvasKey, unsentKey } from "../lib/storeKeys";
import { HOSTED_URL } from "@cadenza/app-state";
import { fakeDisk } from "../test/disk";
import { networkThatSendsOn } from "../test/sendsOn";
import { useSources } from "./useSources";

jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.9.3" }));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };

afterEach(() => {
  jest.restoreAllMocks();
});

it.each(["signed out", "online", "offline"])("removes a source from this phone: %s", async (state) => {
  const logout = `${HOME.url}/api/v1/auth/logout`;
  const fetch = jest.spyOn(globalThis, "fetch").mockImplementation(async (url) => {
    if (url === logout && state === "online") return new Response(null, { status: 204 });
    throw new TypeError("no network");
  });
  const tokens = state === "signed out" ? {} : { [HOME.id]: { kind: "password", token: "home-token" } };
  let owed: OwedSignOut[] = [];
  const store = {
    load: async () => ({ sources: [HOME], tokens }),
    getDevice: async () => null,
    signInOf: () => 0,
    saveSources: jest.fn(async () => undefined),
    signOut: jest.fn(async () => undefined),
    changeOwedSignOuts: async (change: (list: OwedSignOut[]) => OwedSignOut[]) => void (owed = change(owed)),
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const removed = jest.fn();
  const { result } = await renderHook(() => useSources(store, diskOf, { removed }));
  await waitFor(() => expect(result.current.list).toHaveLength(1));
  const before = result.current;
  expect(before.isSignedIn(HOME.id)).toBe(state !== "signed out");
  await act(() => result.current.remove(HOME.id));
  // Also for somebody who still holds what was there before.
  expect(before.isSignedIn(HOME.id)).toBe(false);
  expect(store.saveSources).toHaveBeenCalledWith([]);
  expect(result.current.list).toEqual([]);
  expect(removed.mock.calls).toEqual([[HOME.id]]);
  expect(store.signOut).toHaveBeenCalledWith(HOME.id, false);
  // Only a sign-out the server did not hear of is owed, with the token that ends it.
  expect(owed.map((o) => [o.url, o.token])).toEqual(state === "offline" ? [[HOME.url, { kind: "password", token: "home-token" }]] : []);
  if (state !== "signed out") {
    expect(fetch).toHaveBeenCalledWith(
      logout,
      expect.objectContaining({ method: "POST", headers: expect.objectContaining({ Authorization: "Bearer home-token" }) }),
    );
  }
});

it.each([
  ["your own server", HOME.url, "0.10.0", true],
  ["the hosted service", HOSTED_URL, "0.10.0", true],
  ["a server this app is new enough for", HOME.url, "0.9.3", false],
])("knows when %s needs a newer app", async (_name, url, min, needed) => {
  const source = { id: new URL(url).host, name: "Home", url, addedAt: 0 };
  const version = `${url}/api/v1/version`;
  const fetch = jest.spyOn(globalThis, "fetch").mockImplementation(async (u) => {
    if (u === version) return Response.json({ mode: "public", min_app_version: min });
    throw new TypeError("no network");
  });
  const store = {
    load: async () => ({ sources: [source], tokens: {} }),
    getDevice: async () => null,
    signInOf: () => 0,
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(fetch).toHaveBeenCalledWith(version, expect.anything()));
  await act(async () => undefined);
  expect(result.current.updateFor?.url).toBe(needed ? url : undefined);
  expect(result.current.modes).toEqual(url === HOSTED_URL ? {} : { [source.id]: "Public" });
});

it("gives the library a source's word without making the list anew", async () => {
  let answer = () => {};
  const held = new Promise<void>((go) => (answer = go));
  const asked: string[] = [];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (u) => {
    const path = new URL(String(u)).pathname;
    asked.push(path);
    if (path === "/api/v1/version") return held.then(() => Response.json({ mode: "public", min_app_version: "0.1.0" }));
    if (path === "/api/v1/library") return Response.json({ items: [] });
    if (path === "/api/v1/machines") return Response.json({ machines: [] });
    throw new TypeError("no network");
  });
  const tokens = { [HOME.id]: { kind: "password", token: "home-token" } };
  const store = {
    load: async () => ({ sources: [HOME], tokens }),
    getDevice: async () => null,
    signInOf: () => 0,
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  const lib = () => result.current.library.getState().libs[0];
  await waitFor(() => expect(asked).toContain("/api/v1/version"));
  await act(async () => undefined);
  const { library } = result.current;
  expect(lib()?.source.mode).toBeUndefined();
  await act(async () => answer());
  await waitFor(() => expect(result.current.modes).toEqual({ [HOME.id]: "Public" }));
  result.current.conns[HOME.id]?.sync.stop();
  await waitFor(() => expect(lib()?.reachable).toBe(true));
  expect(result.current.library).toBe(library);
  expect(lib()?.source.mode).toBe("Public");
  // It is asked once: only a source without an answer is asked again.
  await act(async () => void (await library.refresh()));
  expect(asked.filter((p) => p === "/api/v1/version")).toHaveLength(1);
});

it.each([false, true])("tells followers only if a first poll failed and changes may have been missed: %s", async (away) => {
  let offline = away;
  let reads = 0;
  let answer = () => {};
  const asked = new Promise<void>((go) => (answer = go));
  jest.spyOn(globalThis, "fetch").mockImplementation(async (u) => {
    const path = new URL(String(u)).pathname;
    if (path === "/api/v1/events") {
      if (offline) throw new TypeError("offline");
      return asked.then(() => Response.json({ events: [], last: 7 }));
    }
    if (path === "/api/v1/library") {
      reads++;
      return Response.json({ items: [] });
    }
    if (path === "/api/v1/machines") return Response.json({ machines: [] });
    if (path === "/api/v1/version") return Response.json({ mode: "public" });
    if (path === "/api/v1/threads") return Response.json({ threads: [] });
    throw new TypeError("no network");
  });
  const tokens = { [HOME.id]: { kind: "password", token: "home-token" } };
  const store = {
    load: async () => ({ sources: [HOME], tokens }),
    getDevice: async () => null,
    signInOf: () => 0,
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  const told = jest.fn();
  result.current.onChange(told);
  const sync = result.current.conns[HOME.id]!.sync;
  if (away) {
    await waitFor(() => expect(sync.getState().connection).toBe("offline"));
    await waitFor(() => expect(reads).toBe(1));
    offline = false;
    sync.reconnect();
  }
  await act(async () => answer());
  await waitFor(() => expect(sync.getState().cursor).toBe(7));
  expect(told.mock.calls).toEqual(away ? [[HOME.id, undefined]] : []);
  await waitFor(() => expect(reads).toBe(away ? 2 : 1));
  sync.stop();
});

it.each(["online", "offline"])("ends the sign-in on the server that another one takes the place of: %s", async (state) => {
  const ended: string[] = [];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url, init) => {
    const bearer = new Headers(init?.headers).get("Authorization") ?? "";
    if (url === `${HOME.url}/api/v1/me`) return Response.json({ owner_id: bearer });
    if (url !== `${HOME.url}/api/v1/auth/logout` || state === "offline") throw new TypeError("no network");
    ended.push(bearer);
    return new Response(null, { status: 204 });
  });
  let owed: OwedSignOut[] = [];
  const store = {
    load: async () => ({ sources: [HOME], tokens: { [HOME.id]: { kind: "password", token: "ana" } } }),
    getDevice: async () => null,
    signInOf: () => 0,
    signedInAs: async () => true,
    setToken: async () => undefined,
    saveSources: async () => undefined,
    owedSignOuts: async () => owed,
    changeOwedSignOuts: async (change: (list: OwedSignOut[]) => OwedSignOut[]) => void (owed = change(owed)),
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(result.current.conns[HOME.id]?.signedIn).toBe(true));
  await act(async () => void (await result.current.add(HOME.url, { kind: "password", token: "ben" })));
  await act(async () => new Promise((r) => setTimeout(r, 0)));
  expect(ended).toEqual(state === "online" ? ["Bearer ana"] : []);
  expect(owed.map((o) => [o.url, o.token])).toEqual(state === "offline" ? [[HOME.url, { kind: "password", token: "ana" }]] : []);
  expect(result.current.isSignedIn(HOME.id)).toBe(true);
  // The same sign-in once more is none to end.
  await act(async () => void (await result.current.add(HOME.url, { kind: "password", token: "ben" })));
  await act(async () => new Promise((r) => setTimeout(r, 0)));
  expect(ended).not.toContain("Bearer ben");
  expect(result.current.isSignedIn(HOME.id)).toBe(true);
});

it.each(["online", "offline"])("signs out of a source and keeps it in the list: %s", async (state) => {
  const logout = `${HOME.url}/api/v1/auth/logout`;
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url) => {
    if (url === logout && state === "online") return new Response(null, { status: 204 });
    throw new TypeError("no network");
  });
  let owed: OwedSignOut[] = [];
  const store = {
    load: async () => ({ sources: [HOME], tokens: { [HOME.id]: { kind: "password", token: "home-token" } } }),
    getDevice: async () => null,
    signInOf: () => 0,
    signOut: jest.fn(async () => undefined),
    changeOwedSignOuts: async (change: (list: OwedSignOut[]) => OwedSignOut[]) => void (owed = change(owed)),
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(result.current.conns[HOME.id]?.signedIn).toBe(true));
  await act(() => result.current.signOut(HOME.id));
  expect(result.current.list).toHaveLength(1);
  expect(result.current.conns[HOME.id]?.signedIn).toBe(false);
  expect(owed.map((o) => [o.url, o.token])).toEqual(state === "offline" ? [[HOME.url, { kind: "password", token: "home-token" }]] : []);
});

it("asks whose a new sign-in is at its source only", async () => {
  const went = networkThatSendsOn();
  const data = new Map<string, string>();
  const store = createSourceStore({
    getItemAsync: async (k: string) => data.get(k) ?? null,
    setItemAsync: async (k: string, v: string) => void data.set(k, v),
    deleteItemAsync: async (k: string) => void data.delete(k),
  });
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(result.current.list).toEqual([]));
  await act(async () => void (await result.current.add(HOME.url, { kind: "password", token: "ben" })));
  expect(result.current.isSignedIn(HOME.id)).toBe(true);
  expect(went).toEqual([]);
});

it("asks a source at its https address once somebody signed in to it there", async () => {
  const asked: string[] = [];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url, init) => {
    if (new Headers(init?.headers).has("Authorization")) asked.push(new URL(String(url)).origin);
    return Response.json({ owner_id: "o_1" });
  });
  const data = new Map<string, string>();
  const store = createSourceStore({
    getItemAsync: async (k: string) => data.get(k) ?? null,
    setItemAsync: async (k: string, v: string) => void data.set(k, v),
    deleteItemAsync: async (k: string) => void data.delete(k),
  });
  const old = { id: "nas.local", name: "Attic", url: "http://nas.local", addedAt: 0 };
  await store.saveSources([old]);
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(result.current.list).toEqual([old]));
  await act(async () => void (await result.current.add("https://nas.local", { kind: "password", token: "ben" })));
  expect(result.current.list).toEqual([{ ...old, url: "https://nas.local" }]);
  expect(new Set(asked)).toEqual(new Set(["https://nas.local"]));
});

it("a source another device added starts without a sign-in or words an earlier install left for it", async () => {
  jest.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("no network"));
  const left = [tokenKey(HOME.id), unsentKey(HOME.id), unsavedCanvasKey(HOME.id)];
  const token = JSON.stringify({ kind: "password", token: "old" });
  const data = new Map([...left.map((k) => [k, token] as const), [accountKey(HOME.id), "o_1"] as const]);
  const secure = {
    getItemAsync: async (k: string) => data.get(k) ?? null,
    setItemAsync: async (k: string, v: string) => void data.set(k, v),
    deleteItemAsync: async (k: string) => void data.delete(k),
  };
  const store = createSourceStore(secure);
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(result.current.list).toEqual([]));
  await act(() => result.current.addSignedOut(HOME.url, HOME.name));
  expect(result.current.list).toHaveLength(1);
  // What the next start of the app reads.
  expect(await createSourceStore(secure).load()).toMatchObject({ sources: [{ id: HOME.id }], tokens: {} });
  expect(left.filter((k) => data.has(k))).toEqual([]);

  // One in the list keeps what it has.
  await store.setToken(HOME.id, { kind: "password", token: "new" });
  await act(() => result.current.addSignedOut(HOME.url, HOME.name));
  expect(data.has(tokenKey(HOME.id))).toBe(true);
});
