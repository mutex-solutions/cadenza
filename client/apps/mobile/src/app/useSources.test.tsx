// Removing a source ends its sign-in and forgets it on this phone.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import type { OwedSignOut, SourceStore } from "../lib/sourceStore";
import { HOSTED_URL } from "@cadenza/app-state";
import { fakeDisk } from "../test/disk";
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
    saveSources: jest.fn(async () => undefined),
    signOut: jest.fn(async () => undefined),
    changeOwedSignOuts: async (change: (list: OwedSignOut[]) => OwedSignOut[]) => void (owed = change(owed)),
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const removed = jest.fn();
  const left = jest.fn();
  const { result } = await renderHook(() => useSources(store, diskOf, { removed, left }));
  await waitFor(() => expect(result.current.list).toHaveLength(1));
  await act(() => result.current.remove(HOME.id));
  expect(store.saveSources).toHaveBeenCalledWith([]);
  expect(result.current.list).toEqual([]);
  expect(removed.mock.calls).toEqual([[HOME.id]]);
  expect(left.mock.calls).toEqual([[HOME.id]]);
  expect(store.signOut).toHaveBeenCalledWith(HOME.id);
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
  const store = { load: async () => ({ sources: [source], tokens: {} }), getDevice: async () => null } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(fetch).toHaveBeenCalledWith(version, expect.anything()));
  await act(async () => undefined);
  expect(result.current.updateFor?.url).toBe(needed ? url : undefined);
  expect(result.current.modes).toEqual(url === HOSTED_URL ? {} : { [source.id]: "Public" });
});

it("tells who follows a source when its first read of the changes may have missed some", async () => {
  let answer = () => {};
  const asked = new Promise<void>((go) => (answer = go));
  jest.spyOn(globalThis, "fetch").mockImplementation(async (u) => {
    const path = new URL(String(u)).pathname;
    if (path === "/api/v1/events") return asked.then(() => Response.json({ events: [], last: 7 }));
    if (path === "/api/v1/threads") return Response.json({ threads: [] });
    throw new TypeError("no network");
  });
  const tokens = { [HOME.id]: { kind: "password", token: "home-token" } };
  const store = { load: async () => ({ sources: [HOME], tokens }), getDevice: async () => null } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  const told = jest.fn();
  result.current.onChange(told);
  answer();
  await waitFor(() => expect(told.mock.calls).toEqual([[HOME.id, undefined]]));
  result.current.conns[HOME.id]?.sync.stop();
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

it("tells of a source the person signed out of, and of one someone else signed in to", async () => {
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url) => {
    if (String(url).endsWith("/api/v1/me")) return new Response(JSON.stringify({ owner_id: "other" }), { status: 200 });
    throw new TypeError("no network");
  });
  const store = {
    load: async () => ({ sources: [HOME], tokens: { [HOME.id]: { kind: "password", token: "home-token" } } }),
    getDevice: async () => null,
    saveSources: jest.fn(async () => undefined),
    signOut: jest.fn(async () => undefined),
    setToken: jest.fn(async () => undefined),
    signedInAs: jest.fn(async () => true),
    changeOwedSignOuts: async () => undefined,
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const left = jest.fn();
  const { result } = await renderHook(() => useSources(store, diskOf, { left }));
  await waitFor(() => expect(result.current.list).toHaveLength(1));
  await act(() => result.current.signOut(HOME.id));
  expect(left.mock.calls).toEqual([[HOME.id]]);
  await act(async () => void (await result.current.add(HOME.url, { kind: "password", token: "new" })));
  expect(left.mock.calls).toEqual([[HOME.id], [HOME.id]]);
});
